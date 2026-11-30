// What the Browser app shows in the plain browser preview and the demo
// mode, where there is no server: a small web app as if on the VPS.
import { lang } from '../../lib/i18n'
import type { Address } from './address'

const css = `
  *{box-sizing:border-box}body{margin:0;font:14px/1.45 -apple-system,BlinkMacSystemFont,"Segoe UI",sans-serif;color:#1d2433;background:#f4f6fb}
  header{display:flex;align-items:center;gap:12px;padding:14px 24px;background:#1f2a44;color:#fff}
  header b{font-size:16px}header span{opacity:.6;font-size:12px}nav{margin-inline-start:auto;display:flex;gap:18px;font-size:13px;opacity:.85}
  main{padding:22px 24px;display:grid;gap:16px}
  .cards{display:grid;grid-template-columns:repeat(4,1fr);gap:14px}
  .card{background:#fff;border-radius:12px;padding:14px 16px;box-shadow:0 1px 2px #0001}
  .card small{color:#6b7385;font-size:12px}.card div{font-size:22px;font-weight:650;margin-top:4px}
  .up{color:#16a067;font-size:12px}
  table{width:100%;border-collapse:collapse;background:#fff;border-radius:12px;overflow:hidden;box-shadow:0 1px 2px #0001}
  th,td{text-align:start;padding:10px 14px;border-bottom:1px solid #eef0f5;font-size:13px}th{color:#6b7385;font-weight:500;background:#fafbfd}
  .tag{display:inline-block;padding:1px 8px;border-radius:10px;font-size:12px}.paid{background:#e3f6ec;color:#16794a}.new{background:#e6effd;color:#2457c5}.ship{background:#fdf1e1;color:#a5610b}
  .hot{position:fixed;bottom:12px;inset-inline-end:14px;font-size:11px;color:#6b7385;background:#fff;border-radius:8px;padding:4px 8px;box-shadow:0 1px 3px #0002}
`

// The sample shop speaks the UI's language, so screenshots of each
// language read as one.
const sample = {
  vi: {
    nav: ['Tổng quan', 'Đơn hàng', 'Sản phẩm', 'Khách hàng'],
    cards: [
      ['Doanh thu hôm nay', '18,4 tr ₫', '▲ 12% so với hôm qua'],
      ['Đơn mới', '42', '▲ 5'],
      ['Đang giao', '17', ''],
      ['Khách quay lại', '63%', ''],
    ],
    head: ['Đơn', 'Khách', 'Tổng', 'Trạng thái'],
    orders: [
      ['#10482', 'Nguyễn Minh Anh', '1.250.000 ₫', 'paid', 'Đã thanh toán'],
      ['#10481', 'Trần Quốc Bảo', '640.000 ₫', 'ship', 'Đang giao'],
      ['#10480', 'Lê Thu Hà', '2.180.000 ₫', 'new', 'Mới'],
      ['#10479', 'Phạm Gia Huy', '315.000 ₫', 'paid', 'Đã thanh toán'],
      ['#10478', 'Võ Ngọc Lan', '980.000 ₫', 'ship', 'Đang giao'],
    ],
    hmr: 'Vite HMR · đã kết nối',
  },
  en: {
    nav: ['Overview', 'Orders', 'Products', 'Customers'],
    cards: [
      ["Today's revenue", '$7,420', '▲ 12% vs yesterday'],
      ['New orders', '42', '▲ 5'],
      ['Shipping', '17', ''],
      ['Returning customers', '63%', ''],
    ],
    head: ['Order', 'Customer', 'Total', 'Status'],
    orders: [
      ['#10482', 'Emma Carter', '$129.00', 'paid', 'Paid'],
      ['#10481', 'Liam Nguyen', '$64.50', 'ship', 'Shipping'],
      ['#10480', 'Olivia Chen', '$218.00', 'new', 'New'],
      ['#10479', 'Noah Patel', '$31.90', 'paid', 'Paid'],
      ['#10478', 'Ava Müller', '$98.00', 'ship', 'Shipping'],
    ],
    hmr: 'Vite HMR · connected',
  },
  ar: {
    nav: ['نظرة عامة', 'الطلبات', 'المنتجات', 'العملاء'],
    cards: [
      ['إيرادات اليوم', '7,420 دولارًا', 'ارتفاع 12٪ عن أمس'],
      ['طلبات جديدة', '42', '+5'],
      ['قيد الشحن', '17', ''],
      ['العملاء المتكررون', '63٪', ''],
    ],
    head: ['الطلب', 'العميل', 'الإجمالي', 'الحالة'],
    orders: [
      ['#10482', 'Emma Carter', '129.00 دولارًا', 'paid', 'مدفوع'],
      ['#10481', 'Liam Nguyen', '64.50 دولارًا', 'ship', 'قيد الشحن'],
      ['#10480', 'Olivia Chen', '218.00 دولارًا', 'new', 'جديد'],
      ['#10479', 'Noah Patel', '31.90 دولارًا', 'paid', 'مدفوع'],
      ['#10478', 'Ava Müller', '98.00 دولارًا', 'ship', 'قيد الشحن'],
    ],
    hmr: 'Vite HMR · متّصل',
  },
}

function shop(): { html: string; title: string } {
  const d = sample[lang === 'vi' || lang === 'ar' ? lang : 'en']
  const admin = lang === 'ar' ? 'الإدارة' : 'Admin'
  const title = `Davitek Shop · ${admin}`
  const rows = d.orders
    .map(
      ([id, who, total, kind, label]) =>
        `<tr><td>${id}</td><td>${who}</td><td>${total}</td><td><span class="tag ${kind}">${label}</span></td></tr>`,
    )
    .join('')
  const cards = d.cards
    .map(
      ([label, value, trend]) =>
        `<div class="card"><small>${label}</small><div>${value}</div>${trend ? `<span class="up">${trend}</span>` : ''}</div>`,
    )
    .join('')
  const html = `<!doctype html><html lang="${lang}" dir="${lang === 'ar' ? 'rtl' : 'ltr'}"><head><meta charset="utf-8"><title>${title}</title><style>${css}</style></head><body>
  <header><b>Davitek Shop</b><span>${admin} · shop.davitek.com</span><nav>${d.nav.map((n) => `<a>${n}</a>`).join('')}</nav></header>
  <main>
    <div class="cards">${cards}</div>
    <table><thead><tr>${d.head.map((h) => `<th>${h}</th>`).join('')}</tr></thead><tbody>${rows}</tbody></table>
  </main>
  <div class="hot">⚡ ${d.hmr}</div>
</body></html>`
  return { html, title }
}

function nginx(): { html: string; title: string } {
  const title = lang === 'ar' ? 'مرحبًا بك في Nginx!' : 'Welcome to nginx!'
  const message =
    lang === 'ar'
      ? 'ظهور هذه الصفحة يعني أن خادم Nginx مثبّت ويعمل بنجاح.'
      : 'If you see this page, the nginx web server is successfully installed and working.'
  const html = `<!doctype html><html lang="${lang === 'ar' ? 'ar' : 'en'}" dir="${lang === 'ar' ? 'rtl' : 'ltr'}"><head><meta charset="utf-8"><title>${title}</title><style>body{width:min(35em,90%);margin:40px auto;font-family:Tahoma,Verdana,Arial,sans-serif}</style></head><body>
  <h1>${title}</h1><p>${message}</p></body></html>`
  return { html, title }
}

/** The page at a demo address. */
export function demoPage(a: Address): { html: string; title: string } {
  return a.port === 80 ? nginx() : shop()
}
