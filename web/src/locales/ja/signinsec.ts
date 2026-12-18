import type { SigninSecKey } from "../signinsec.i18n";

export const signinSecStrings: Record<SigninSecKey, string> = {
  ssoProvisionUnverified: "未確認のメールアドレスでもユーザーを作成",
  ssoProvisionUnverifiedDesc: "オンにすると、ID プロバイダーが email_verified を送らない場合でも新しいユーザーを作成します。アカウント所有者が任意のアドレスを設定できるプロバイダーでは許可ドメインの制限を回避できるため、オフのままにしてください。このオプションができる前に保存された設定は、以前の動作を保つためオンになっています。",
  siRecoveryLeft: "リカバリーコード残り {n} 個",
  siEnrollNoCode: "コードなしで登録可能 · 登録コードを発行してください",
  siEnrollCodeExpired: "登録コードの有効期限切れ",
  siEnrollCodeUntil: "登録コード {date} まで",
  siIssueEnrollCode: "登録コードを発行",
  siEnrollCodeIssued: "新しい登録コードを発行しました",
  siEnrollCodeTitle: "2 段階認証の登録コード",
  siEnrollCodeDesc: "ユーザーは初回サインインで認証アプリを登録するとき、パスワードと一緒にこのコードを入力します。パスワードとは別の経路で渡してください。",
  siEnrollCodeWarn: "このコードは今だけ表示されます。なくした場合は新しいコードを発行してください。新しいコードを発行すると以前のコードは使えなくなります。",
  hlPinShort: "この PIN は 4 文字で足りていた時期に設定されたため、6 文字より短い可能性があります。短い PIN は多数のアドレスから推測されやすいため、6 文字以上の新しい PIN を設定してください。",
  rule_signin_failed: "ログインページでの失敗の繰り返し",
  ruled_signin_failed: "1 つのホストのログインページで失敗または制限されたサインインがしきい値を超えたときに通知します。クライアントのアドレスに関係なく合算します。",
  rule_signin_2fa: "サインインユーザーの 2 段階認証",
  ruled_signin_2fa: "サインインユーザーが認証アプリを登録したとき、またはリカバリーコードでサインインしたときに通知します。",
};
