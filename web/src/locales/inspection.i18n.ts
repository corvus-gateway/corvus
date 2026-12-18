// Request bodies above the inspection limit, attack-pattern exemptions (proxy host form)
// and the body inspection state rule field — Korean source strings.
export const koInspection = {
  bodyOversize: "검사 한도를 넘는 본문",
  bodyOversizeDesc: "검사 크기 한도보다 큰 본문은 검사할 수 없습니다. 거부하면 413으로 응답합니다. 큰 파일을 올리는 경로는 아래에 넣어 통과시키세요.",
  bodyOversizeBlock: "거부",
  bodyOversizePass: "통과(검사 안 함)",
  bodyOversizePassWarn: "한도보다 큰 본문은 검사 없이 백엔드로 갑니다. 페이로드 앞에 내용을 채워 넣으면 본문 검사와 본문 규칙을 피할 수 있습니다.",
  bodyOversizePaths: "큰 본문을 통과시킬 경로",
  bodyOversizePathsHint: "이 경로로 시작하는 요청은 한도보다 큰 본문도 검사 없이 통과합니다(파일 업로드 등). 예: /upload, /api/files",
  exploitExempt: "공격 패턴 예외",
  exploitExemptHint: "정상 요청이 공격 패턴으로 차단될 때, 해당 범주를 이 호스트 전체나 특정 경로에서만 끕니다. 일치한 요청은 exempt:<범주>로 기록되지만 자동 차단과 보안 알림에는 세지 않습니다.",
  exploitExemptAdd: "예외 추가",
  exploitExemptPath: "경로(비우면 호스트 전체)",
  exploitExemptCategory: "범주",
  exCat_traversal: "경로 순회",
  exCat_dotfile: "숨김 파일(.env, .git)",
  exCat_scanner: "스캐너 경로",
  exCat_sqli: "SQL 인젝션",
  exCat_xss: "XSS",
  exCat_lfi: "로컬 파일 포함",
  "exCat_php-cgi": "PHP-CGI 인자",
  "exCat_php-code": "PHP 코드",
  exCat_log4shell: "Log4Shell",
  bodyStateHint: "none: 본문 없음 · complete: 전부 검사함 · too_large: 검사 한도 초과 · uninspectable: 압축, 지원하지 않는 문자셋, 깨진 multipart 등으로 검사할 수 없음",
};

export type InspectionKey = keyof typeof koInspection;
