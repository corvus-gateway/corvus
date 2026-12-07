import type { BackendTlsKey } from "../backendtls.i18n";

export const backendTlsStrings: Record<BackendTlsKey, string> = {
  btVerify: "校验后端证书",
  btVerifyDesc: "只有当后端证书由受信任的 CA 签发且与名称匹配时，请求才会发往 HTTPS 后端。校验失败时不会发送任何内容（不含 Cookie、不含 Authorization 头），访客会收到 502。",
  btOffWarnTitle: "后端证书未被校验",
  btOffWarn: "与后端的连接是加密的，但网关不检查对端是否为真正的后端。仅当你信任网关与后端之间的网络时才可关闭此项。对于自签名证书，更安全的做法是开启校验，并在下方粘贴该证书（或你的私有 CA）。",
  btName: "证书名称",
  btNameHint: "证书必须签发给的名称（同时作为 SNI 发送）。留空则使用转发主机名。当转发主机是 IP 地址或证书中不包含的内部名称时，请填写此项。",
  btCa: "受信任的 CA 证书（PEM）",
  btCaHint: "留空则使用公共 CA（系统证书库）。粘贴私有 CA 或后端自签名证书后，此主机将只信任该证书。",
  ccCertificateTitle: "证书不受信任",
  ccCertificateHint: "后端以 TLS 应答，但其证书不受信任或签发给其他名称。请检查证书名称，或在“受信任的 CA 证书”下粘贴你的私有 CA 或自签名证书。若你信任该网络，也可对此主机关闭校验。",
};
