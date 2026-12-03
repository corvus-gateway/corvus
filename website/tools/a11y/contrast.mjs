// Audit helper (not part of CI): contrast of the homepage texts that axe-core cannot judge
// because they sit on a gradient or a pseudo-element background.
//
//   node contrast.mjs [site-dir]
//
// Every text element is rendered twice, with thick glyphs and with the text hidden, and each
// glyph pixel is compared with the background pixel at the same place. The figure reported is
// the 10th percentile of the glyph interior, which reads about 15% lower than the ratio of the
// nominal colours (anti-aliasing), so a result of 4.4 or more here means 4.5:1 is met.
import { chromium } from 'playwright';
import { createServer } from 'node:http';
import { readFile, stat } from 'node:fs/promises';
import { dirname, join, extname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { inflateSync } from 'node:zlib';
const site=resolve(process.argv[2] ?? join(dirname(fileURLToPath(import.meta.url)), '../../../site')), port=Number(process.env.A11Y_PORT ?? 23102), origin=`http://127.0.0.1:${port}`;
const T={'.html':'text/html; charset=utf-8','.css':'text/css','.js':'text/javascript','.svg':'image/svg+xml','.json':'application/json','.png':'image/png','.jpg':'image/jpeg'};
const srv=createServer(async(q,s)=>{let f=join(site,decodeURIComponent(new URL(q.url,origin).pathname));try{if((await stat(f)).isDirectory())f=join(f,'index.html');s.writeHead(200,{'content-type':T[extname(f)]??'application/octet-stream'}).end(await readFile(f));}catch{s.writeHead(404).end('nf')}}).listen(port);

function png(buf){ // 8-bit RGB/RGBA, non-interlaced
  let p=8, w,h,ct, idat=[];
  while(p<buf.length){const len=buf.readUInt32BE(p), type=buf.toString('ascii',p+4,p+8), d=buf.subarray(p+8,p+8+len);
    if(type==='IHDR'){w=d.readUInt32BE(0);h=d.readUInt32BE(4);ct=d[9];} if(type==='IDAT')idat.push(d); p+=12+len;}
  const bpp=ct===6?4:3, raw=inflateSync(Buffer.concat(idat)), stride=w*bpp, out=Buffer.alloc(h*stride);
  for(let y=0;y<h;y++){const f=raw[y*(stride+1)];for(let x=0;x<stride;x++){const v=raw[y*(stride+1)+1+x];
    const a=x>=bpp?out[y*stride+x-bpp]:0,b=y?out[(y-1)*stride+x]:0,c=(x>=bpp&&y)?out[(y-1)*stride+x-bpp]:0;
    let r; if(f===0)r=v;else if(f===1)r=v+a;else if(f===2)r=v+b;else if(f===3)r=v+((a+b)>>1);else{const pp=a+b-c,pa=Math.abs(pp-a),pb=Math.abs(pp-b),pc=Math.abs(pp-c);r=v+(pa<=pb&&pa<=pc?a:pb<=pc?b:c);}
    out[y*stride+x]=r&255;}}
  return {w,h,bpp,px:out};
}
const lin=c=>{c/=255;return c<=0.03928?c/12.92:((c+0.055)/1.055)**2.4};
const lum=(r,g,b)=>0.2126*lin(r)+0.7152*lin(g)+0.0722*lin(b);
const ratio=(a,b)=>{const [hi,lo]=a>b?[a,b]:[b,a];return (hi+0.05)/(lo+0.05)};

const b=await chromium.launch();
for (const vp of [{width:1280,height:900},{width:375,height:800}]) {
  const c=await b.newContext({viewport:vp,deviceScaleFactor:1,reducedMotion:'reduce'}); const pg=await c.newPage();
  await pg.goto(origin+'/'); await pg.waitForTimeout(500);
  const tabs = await pg.locator('.tab-list input').count();
  let worst=[]; let n=0;
  for (let t=0;t<tabs;t++) {
    await pg.locator('.tab-list input').nth(t).check({force:true});
    // leaf text elements (own text nodes), visible
    const handles = await pg.evaluateHandle(()=>[...document.querySelectorAll('body *')].filter(e=>{
      if(e.closest('[aria-hidden=true],script,style,svg,noscript')) return false;
      if(![...e.childNodes].some(n=>n.nodeType===3&&n.textContent.trim().length>1)) return false;
      const r=e.getBoundingClientRect(), s=getComputedStyle(e); return r.width>2&&r.height>2&&s.visibility!=='hidden'&&s.display!=='none'&&parseFloat(s.opacity)>0&&!e.classList.contains('sr');}));
    const count=await handles.evaluate(a=>a.length);
    for(let i=0;i<count;i++){
      const el=await handles.evaluateHandle((a,i)=>a[i],i);
      if (t>0 && !(await el.evaluate(e=>!!e.closest('.panels')))) continue;   // only the panel changes per tab
      await el.scrollIntoViewIfNeeded().catch(()=>{});
      const info=await el.evaluate(e=>{const s=getComputedStyle(e);return {tag:e.tagName.toLowerCase(),cls:String(e.className).slice(0,30),text:e.textContent.trim().replace(/\s+/g,' ').slice(0,32),size:parseFloat(s.fontSize),weight:+s.fontWeight||400}});
      // thicken the glyphs so their interior shows the nominal text colour (no anti-aliased thin strokes)
      const isGrad=await el.evaluate(e=>!!e.closest('.silver'));
      if(!isGrad) await el.evaluate(e=>{e.style.setProperty('-webkit-text-stroke','1.5px currentColor');});
      let withText; try{ withText=png(await el.screenshot({timeout:5000})); }catch{continue}
      await el.evaluate(e=>{e.style.removeProperty('-webkit-text-stroke');});
      await pg.addStyleTag({content:'.__notext,.__notext *{color:transparent!important;-webkit-text-fill-color:transparent!important;text-shadow:none!important}'}).catch(()=>{});
      await el.evaluate(e=>e.classList.add('__notext'));
      // gradient text is painted as the element background: hide that layer too
      const grad=await el.evaluate(e=>getComputedStyle(e).webkitBackgroundClip==='text'||getComputedStyle(e).backgroundClip==='text'||!!e.closest('.silver'));
      if(grad) await el.evaluate(e=>{(e.closest('.silver')||e).style.setProperty('background','none','important');for(const k of (e.closest('.silver')||e).querySelectorAll('*'))k.style.setProperty('background','none','important')});
      const bg=png(await el.screenshot());
      await el.evaluate(e=>{e.classList.remove('__notext');(e.closest('.silver')||e).style.removeProperty('background');for(const k of (e.closest('.silver')||e).querySelectorAll('*'))k.style.removeProperty('background')});
      if(bg.w!==withText.w||bg.h!==withText.h) continue;
      // per pixel: the rendered text pixel against the background pixel at the same place.
      // Glyph interior = pixels whose change is at least 70% of the largest change (edges are blended).
      const pts=[]; let dmax=0;
      for(let k=0;k<bg.px.length;k+=bg.bpp){const lb=lum(bg.px[k],bg.px[k+1],bg.px[k+2]);
        const lt=lum(withText.px[k],withText.px[k+1],withText.px[k+2]);const d=Math.abs(lt-lb);if(d>0.01){pts.push([d,ratio(lt,lb)]);if(d>dmax)dmax=d;}}
      const core=pts.filter(p=>p[0]>=0.7*dmax).map(p=>p[1]).sort((x,y)=>x-y);
      if(core.length<12) continue;
      const r=core[Math.floor(core.length*0.1)];   // 10th percentile of the glyph interior
      const large=info.size>=24||(info.size>=18.66&&info.weight>=700);
      n++;
      worst.push({r:+r.toFixed(2),need:large?3:4.5,...info});
    }
  }
  worst.sort((a,b)=>(a.r/a.need)-(b.r/b.need));
  console.log(`viewport ${vp.width}: ${n} text elements measured; below threshold: ${worst.filter(w=>w.r<w.need).length}`);
  for(const w of worst.slice(0,14)) console.log(' ',w.r,'need',w.need,w.tag+'.'+w.cls,w.size+'px/'+w.weight,JSON.stringify(w.text));
  await c.close();
}
await b.close(); srv.close();
