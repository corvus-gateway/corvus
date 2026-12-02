#!/bin/sh
# Builds OpenResty from verified sources into /usr/local/openresty (run inside alpine:3.24).
# Why not the official image: as of 2026-11-03 `openresty:1.31.8.1-alpine` links OpenSSL 3.5.8
# (missing the 2026-09-29 OpenSSL fixes) and the `-alpine-apk` variant is based on EOL Alpine 3.18.
#
# Supply chain: every tarball is checked against a pinned SHA-256 (values verified against
# upstream: OpenResty PGP signature by Yichun Zhang 2545 1EB0 8846 0026 195B D62C B550 E09E A0E9 8066,
# OpenSSL's published .sha256, PCRE2 GitHub release digest, zlib.net SHA-256).
#
# Attack surface: only the modules Corvus needs. HTTP/3 (QUIC), mp4, flv, dav, mail, image_filter,
# xslt, geoip, ssi-related extras are NOT compiled in.
set -eu

OPENRESTY_VERSION=1.31.9.1
OPENRESTY_SHA256=71d49935bdc186dafc1f4b0a8ba44dba1bf4abc8ca52d4621f2039ec8fdcc95f
OPENSSL_VERSION=3.5.10
OPENSSL_SHA256=809c73022dfbda5dc7c6c6908cb838d59cbbace61c02f4e6b5cbf0b3c456ca03
PCRE2_VERSION=10.49
PCRE2_SHA256=929f0b20e62879252a15886b06c89f1edef61a363cbd5826fb041080a5e557ae
ZLIB_VERSION=1.4
ZLIB_SHA256=02dd159783677a749c04adbdd02b55b8a2bcc7e054f51b76b549199a916ad584
JOBS=${JOBS:-1}

# Toolchain variables from the caller (docker build --build-arg CC=… CFLAGS=… LDFLAGS=…, or the
# environment when this script is run by hand). They are added after the project's own flags,
# never instead of them: CFLAGS/CPPFLAGS reach nginx and its modules, OpenSSL, PCRE2, zlib and
# LuaJIT; LDFLAGS reaches the nginx and LuaJIT link steps (the three libraries are static).
# The variables are then removed from the environment: nginx's Makefile assigns CFLAGS itself,
# and make would export that value (with -Werror and nginx's include paths) to the OpenSSL,
# PCRE2 and zlib builds it starts.
USER_CC=${CC:-}
USER_CFLAGS=$(echo "${CPPFLAGS:-} ${CFLAGS:-}" | sed 's/^ *//; s/ *$//')
USER_LDFLAGS=${LDFLAGS:-}
unset CC CFLAGS CPPFLAGS LDFLAGS
[ -z "$USER_CC" ] || export CC="$USER_CC"      # OpenSSL's ./config reads CC from the environment
# Hardening flags of the project. PCRE2 and zlib get them too: OpenResty's configure would
# otherwise compile both with "-g" only (no optimisation, so no _FORTIFY_SOURCE either).
BASE_CFLAGS="-O2 -fstack-protector-strong -D_FORTIFY_SOURCE=2 -fPIC"
BASE_LDFLAGS="-Wl,-z,relro -Wl,-z,now -pie"

apk add --no-cache build-base perl linux-headers curl ca-certificates >/dev/null

mkdir -p /build && cd /build
fetch() { # url sha256 file
  curl -fsSL --retry 3 -o "$3" "$1"
  echo "$2  $3" | sha256sum -c -
}
fetch "https://openresty.org/download/openresty-${OPENRESTY_VERSION}.tar.gz" "$OPENRESTY_SHA256" openresty.tar.gz
fetch "https://github.com/openssl/openssl/releases/download/openssl-${OPENSSL_VERSION}/openssl-${OPENSSL_VERSION}.tar.gz" "$OPENSSL_SHA256" openssl.tar.gz
fetch "https://github.com/PCRE2Project/pcre2/releases/download/pcre2-${PCRE2_VERSION}/pcre2-${PCRE2_VERSION}.tar.gz" "$PCRE2_SHA256" pcre2.tar.gz
fetch "https://github.com/madler/zlib/releases/download/v${ZLIB_VERSION}/zlib-${ZLIB_VERSION}.tar.gz" "$ZLIB_SHA256" zlib.tar.gz
for f in *.tar.gz; do tar xzf "$f"; done

# Repeatable output: OpenSSL embeds a build date ("built on") taken from SOURCE_DATE_EPOCH.
# Use the date of the verified OpenSSL source unless the caller sets one, so the same inputs
# give the same bits whenever and wherever they are built (deploy/dev/repro-check.sh).
: "${SOURCE_DATE_EPOCH:=$(stat -c %Y "openssl-${OPENSSL_VERSION}/VERSION.dat")}"
export SOURCE_DATE_EPOCH
# The compiler, linker and C library come from Alpine's package repository, which is updated
# in place. Record exactly what was used; the file is installed next to the binaries.
{
  echo "alpine $(cat /etc/alpine-release) $(uname -m)"
  echo "openresty ${OPENRESTY_VERSION} ${OPENRESTY_SHA256}"
  echo "openssl ${OPENSSL_VERSION} ${OPENSSL_SHA256}"
  echo "pcre2 ${PCRE2_VERSION} ${PCRE2_SHA256}"
  echo "zlib ${ZLIB_VERSION} ${ZLIB_SHA256}"
  echo "source-date-epoch ${SOURCE_DATE_EPOCH}"
  echo "cc ${USER_CC:-cc}"
  echo "cflags ${BASE_CFLAGS}${USER_CFLAGS:+ $USER_CFLAGS}"
  echo "ldflags ${BASE_LDFLAGS}${USER_LDFLAGS:+ $USER_LDFLAGS}"
  apk info -v 2>/dev/null | LC_ALL=C sort | sed 's/^/apk /'
} > /build/BUILD-ENV

cd "openresty-${OPENRESTY_VERSION}"
# OpenResty 1.31.9.1 bundles nginx 1.31.9 (the 2026-11-18 security fixes). No temporary patches
# right now; see deploy/openresty/patches/README.md for how to apply one when needed.
# OpenSSL, PCRE2 and zlib are compiled in statically from the verified sources above.
# Options that are only passed when the caller asked for them.
set --
[ -z "$USER_CC" ] || set -- "$@" "--with-cc=$USER_CC"
[ -z "$USER_LDFLAGS" ] || set -- "$@" "--with-luajit-ldflags=$USER_LDFLAGS"
# Nothing here strips: nginx's install copies the binary as linked, and OpenResty builds LuaJIT
# with TARGET_STRIP=@: CCDEBUG=-g. nginx, LuaJIT, OpenSSL, PCRE2 and zlib are all compiled with
# -g, so the installed binaries keep their symbols and DWARF data.
./configure -j"$JOBS" "$@" \
  --prefix=/usr/local/openresty \
  --with-cc-opt="${BASE_CFLAGS}${USER_CFLAGS:+ $USER_CFLAGS}" \
  --with-ld-opt="${BASE_LDFLAGS}${USER_LDFLAGS:+ $USER_LDFLAGS}" \
  --with-openssl="/build/openssl-${OPENSSL_VERSION}" \
  --with-openssl-opt="no-weak-ssl-ciphers no-ssl3 no-tls1 no-tls1_1 no-dtls no-quic no-comp no-legacy${USER_CFLAGS:+ $USER_CFLAGS}" \
  --with-pcre="/build/pcre2-${PCRE2_VERSION}" --with-pcre-jit \
  --with-pcre-opt="${BASE_CFLAGS}${USER_CFLAGS:+ $USER_CFLAGS}" \
  --with-zlib="/build/zlib-${ZLIB_VERSION}" \
  --with-zlib-opt="${BASE_CFLAGS}${USER_CFLAGS:+ $USER_CFLAGS}" \
  --with-compat --with-threads --with-file-aio \
  --with-http_ssl_module --with-http_v2_module --with-http_realip_module \
  --with-http_stub_status_module --with-http_gzip_static_module --with-http_gunzip_module \
  --with-http_auth_request_module --with-http_secure_link_module \
  --with-stream --with-stream_ssl_module --with-stream_ssl_preread_module --with-stream_realip_module \
  --without-mail_pop3_module --without-mail_imap_module --without-mail_smtp_module \
  --without-http_ssi_module --without-http_autoindex_module --without-http_userid_module \
  --without-http_memcached_module --without-http_empty_gif_module --without-http_browser_module \
  --without-http_uwsgi_module --without-http_scgi_module --without-http_fastcgi_module \
  --without-http_redis2_module --without-http_memc_module --without-http_rds_json_module \
  --without-http_rds_csv_module --without-lua_rds_parser --without-http_xss_module \
  --without-http_coolkit_module --without-http_form_input_module --without-http_echo_module \
  --without-lua_resty_mysql --without-lua_resty_memcached --without-lua_resty_upload \
  --without-lua_resty_websocket \
  --with-luajit-xcflags="-DLUAJIT_NUMMODE=2 -DLUAJIT_ENABLE_LUA52COMPAT${USER_CFLAGS:+ $USER_CFLAGS}"
make -j"$JOBS"
make install
rm -rf /usr/local/openresty/nginx/html /usr/local/openresty/pod
install -m 0644 /build/BUILD-ENV /usr/local/openresty/BUILD-ENV
# Prove what was built.
/usr/local/openresty/bin/openresty -V
