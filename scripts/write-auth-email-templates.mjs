import { mkdir, writeFile } from "node:fs/promises";
import path from "node:path";
import { root } from "./go.mjs";

const copy = {
  id: {
    lang: "id", tagline: "SATU DUNIA, BANYAK CERITA", fallback: "Jika tombol tidak terbuka, salin tautan berikut ke browser:",
    expiry: "Tautan ini berlaku sesuai batas waktu keamanan akun. Gunakan tautan terbaru yang kamu minta.",
    footer: "Email otomatis untuk akun NUSA. Jangan bagikan tautan ini kepada siapa pun.",
    confirmation: { subject: "Konfirmasikan email akun NUSA", title: "Selamat datang di NUSA.", intro: "Satu langkah lagi sebelum memulai ceritamu. Konfirmasikan alamat email untuk mengaktifkan akses akunmu.", button: "Konfirmasikan email", note: "Jika kamu tidak mendaftar di NUSA, abaikan email ini." },
    recovery: { subject: "Pulihkan akses akun NUSA", title: "Kembali ke ceritamu.", intro: "Kami menerima permintaan untuk mengatur ulang kata sandi akun NUSA. Buka tautan di bawah untuk membuat kata sandi baru. Progres karaktermu tetap tersimpan.", button: "Atur kata sandi baru", note: "Jika kamu tidak meminta pemulihan, abaikan email ini. Kata sandimu tidak berubah sampai kamu menyelesaikan prosesnya." },
  },
  en: {
    lang: "en", tagline: "ONE WORLD, MANY STORIES", fallback: "If the button does not open, copy this link into your browser:",
    expiry: "This link follows your account's security expiry settings. Use the most recent link you requested.",
    footer: "An automated email for your NUSA account. Do not share this link with anyone.",
    confirmation: { subject: "Confirm your NUSA email", title: "Welcome to NUSA.", intro: "One more step before your story begins. Confirm your email address to activate access to your account.", button: "Confirm email", note: "If you did not register for NUSA, you can ignore this email." },
    recovery: { subject: "Recover your NUSA account", title: "Return to your story.", intro: "We received a request to reset your NUSA account password. Open the link below to choose a new password. Your character's progress stays saved.", button: "Set a new password", note: "If you did not request recovery, ignore this email. Your password stays unchanged until you complete the process." },
  },
};
for (const [locale, language] of Object.entries(copy)) {
  const directory = path.join(root, "deployments", "supabase", "email", locale);
  await mkdir(directory, { recursive: true });
  for (const kind of ["confirmation", "recovery"]) {
    const text = language[kind];
    const html = `<!doctype html>
<html lang="${language.lang}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>${text.subject}</title></head>
<body style="margin:0;padding:0;background:#f4f5ed;color:#263b30;font-family:Arial,Helvetica,sans-serif;">
<div style="display:none;max-height:0;overflow:hidden;opacity:0;">${text.subject}</div>
<table role="presentation" width="100%" cellspacing="0" cellpadding="0" border="0" style="background:#f4f5ed;"><tr><td align="center" style="padding:32px 16px;">
<table role="presentation" width="560" cellspacing="0" cellpadding="0" border="0" style="width:100%;max-width:560px;background:#ffffff;border:1px solid #dde4d7;border-radius:16px;">
<tr><td style="padding:32px 28px 24px;border-bottom:1px solid #e7ebdf;"><div style="color:#315c49;font-size:26px;font-weight:bold;letter-spacing:5px;">NUSA</div><div style="margin-top:8px;color:#647565;font-size:10px;letter-spacing:1.5px;">${language.tagline}</div></td></tr>
<tr><td style="padding:30px 28px;"><h1 style="margin:0 0 18px;font-family:Georgia,serif;font-size:31px;line-height:1.2;font-weight:normal;">${text.title}</h1>
<p style="margin:0 0 24px;font-size:15px;line-height:1.7;color:#4c5e50;">${text.intro}</p>
<table role="presentation" cellspacing="0" cellpadding="0" border="0"><tr><td bgcolor="#315c49" style="border-radius:7px;"><a href="{{ .ConfirmationURL }}" style="display:inline-block;padding:15px 23px;border:1px solid #315c49;border-radius:7px;color:#ffffff;text-decoration:none;font-size:15px;font-weight:bold;">${text.button}</a></td></tr></table>
<p style="margin:20px 0;font-size:12px;line-height:1.6;color:#738070;">${language.expiry}</p>
<p style="margin:24px 0 8px;font-size:12px;line-height:1.6;color:#647565;">${language.fallback}</p>
<p style="margin:0;font-size:12px;line-height:1.6;word-break:break-all;overflow-wrap:anywhere;"><a href="{{ .ConfirmationURL }}" style="color:#315c49;">{{ .ConfirmationURL }}</a></p>
<p style="margin:26px 0 0;padding:16px;background:#f0f4e9;border-radius:8px;font-size:12px;line-height:1.7;color:#52634f;">${text.note}</p>
</td></tr><tr><td style="padding:20px 28px;border-top:1px solid #e7ebdf;color:#7a8676;font-size:11px;line-height:1.6;">${language.footer}</td></tr>
</table></td></tr></table>
</body></html>
`;
    await writeFile(path.join(directory, `${kind}.html`), html);
    await writeFile(path.join(directory, `${kind}.subject.txt`), text.subject + "\n");
  }
}
console.log("NUSA confirmation/recovery templates generated for ID and EN. No provider settings changed or emails sent.");
