import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from 'react'

export type Lang = 'en' | 'ar'

const en = {
  'nav.home': 'Home', 'nav.inbox': 'Approvals', 'nav.requests': 'Requests', 'nav.new': 'New request', 'nav.dashboard': 'Dashboard', 'nav.finance': 'Finance',
  'nav.projects': 'Projects and trips', 'nav.delegation': 'Delegation', 'nav.admin': 'Admin', 'nav.audit': 'Audit', 'nav.demo': 'Demo switcher', 'nav.signout': 'Sign out',
  'status.draft': 'Draft', 'status.submitted': 'Submitted', 'status.in_review': 'In review', 'status.changes_requested': 'Changes requested', 'status.approved': 'Approved',
  'status.revision_pending': 'Revision pending', 'status.invoiced': 'Invoiced', 'status.paid': 'Paid', 'status.closed': 'Closed', 'status.rejected': 'Rejected',
  'status.withdrawn': 'Withdrawn', 'status.cancelled': 'Cancelled',
  'home.waiting': 'Waiting for me', 'home.mine': 'My requests', 'home.allclear': 'All clear',
  'inbox.title': 'Approvals', 'inbox.allclear': 'All clear', 'inbox.allclear.body': 'Nothing is waiting for you. New requests appear here the moment they reach your step.',
  'action.approve': 'Approve', 'action.reject': 'Reject', 'action.undo': 'Undo', 'action.submit': 'Submit for approval', 'action.back': 'Back', 'action.next': 'Continue', 'action.cancel': 'Cancel', 'action.save': 'Save',
  'slide.label': 'Slide to approve', 'slide.hold': 'Hold to approve',
  'theme.dark': 'Dark', 'theme.light': 'Light', 'lang.toggle': 'العربية',
  'signin.title': 'Approve spend before it happens.', 'signin.sso': 'Continue with Orvane SSO', 'signin.demo': 'Reviewing? Sign in as any role from the demo switcher.',
} as const

const ar: Partial<Record<keyof typeof en, string>> = {
  'nav.home': 'الرئيسية', 'nav.inbox': 'الموافقات', 'nav.requests': 'الطلبات', 'nav.new': 'طلب جديد', 'nav.dashboard': 'لوحة المتابعة', 'nav.finance': 'المالية',
  'nav.projects': 'المشاريع والرحلات', 'nav.delegation': 'التفويض', 'nav.admin': 'الإدارة', 'nav.audit': 'التدقيق', 'nav.demo': 'تبديل المستخدم', 'nav.signout': 'تسجيل الخروج',
  'status.draft': 'مسودة', 'status.submitted': 'مُقدَّم', 'status.in_review': 'قيد المراجعة', 'status.changes_requested': 'مطلوب تعديل', 'status.approved': 'معتمد',
  'status.revision_pending': 'مراجعة معلّقة', 'status.invoiced': 'تمت الفوترة', 'status.paid': 'مدفوع', 'status.closed': 'مغلق', 'status.rejected': 'مرفوض',
  'status.withdrawn': 'مسحوب', 'status.cancelled': 'ملغى',
  'home.waiting': 'بانتظاري', 'home.mine': 'طلباتي', 'home.allclear': 'لا شيء معلّق',
  'inbox.title': 'الموافقات', 'inbox.allclear': 'لا شيء معلّق', 'inbox.allclear.body': 'لا شيء بانتظارك. تظهر الطلبات الجديدة هنا فور وصولها إلى خطوتك.',
  'action.approve': 'اعتماد', 'action.reject': 'رفض', 'action.undo': 'تراجع', 'action.submit': 'تقديم للموافقة', 'action.back': 'رجوع', 'action.next': 'متابعة', 'action.cancel': 'إلغاء', 'action.save': 'حفظ',
  'slide.label': 'اسحب للاعتماد', 'slide.hold': 'اضغط مطولاً للاعتماد',
  'theme.dark': 'داكن', 'theme.light': 'فاتح', 'lang.toggle': 'English',
  'signin.title': 'اعتمد الإنفاق قبل أن يحدث.', 'signin.sso': 'المتابعة عبر الدخول الموحد', 'signin.demo': 'للمراجعة؟ سجّل الدخول بأي دور من صفحة التبديل.',
}

export type Key = keyof typeof en

interface Ctx { lang: Lang; setLang: (l: Lang) => void; t: (k: Key | (string & {})) => string; dir: 'ltr' | 'rtl'; locale: string }
const I18n = createContext<Ctx | null>(null)

export function I18nProvider({ children }: { children: ReactNode }) {
  const [lang, setLangState] = useState<Lang>(() => (document.documentElement.lang === 'ar' ? 'ar' : 'en'))
  const dir = lang === 'ar' ? 'rtl' : 'ltr'
  useEffect(() => {
    document.documentElement.lang = lang
    document.documentElement.dir = dir
  }, [lang, dir])
  const setLang = useCallback((l: Lang) => {
    try { localStorage.setItem('pf-lang', l) } catch { /* ignore */ }
    setLangState(l)
  }, [])
  const t = useCallback((k: string) => (lang === 'ar' ? ar[k as Key] : undefined) ?? (en as Record<string, string>)[k] ?? k, [lang])
  const value = useMemo(() => ({ lang, setLang, t, dir: dir as 'ltr' | 'rtl', locale: lang === 'ar' ? 'ar-AE-u-nu-latn' : 'en-GB' }), [lang, setLang, t, dir])
  return <I18n.Provider value={value}>{children}</I18n.Provider>
}

export function useI18n(): Ctx {
  const c = useContext(I18n)
  if (!c) throw new Error('I18nProvider missing')
  return c
}
export const useT = () => useI18n().t
