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
  'ui.morningBrief': 'Morning brief', 'ui.newRequest': 'New request', 'ui.openApprovals': 'Open approvals', 'ui.waitingForMe': 'Waiting for me', 'ui.myOpen': 'My open requests', 'ui.overdue': 'Overdue', 'ui.approvedWeek': 'Approved this week',
  'ui.allApprovals': 'All approvals', 'ui.allRequests': 'All requests', 'ui.reject': 'Reject', 'ui.details': 'Details', 'ui.openRequest': 'Open request', 'ui.continue': 'Continue', 'ui.back': 'Back', 'ui.cancel': 'Cancel', 'ui.submit': 'Submit for approval',
  'ui.overview': 'Overview', 'ui.revisions': 'Revisions', 'ui.comments': 'Comments', 'ui.audit': 'Audit', 'ui.approvalRail': 'Approval rail', 'ui.waitingForYou': 'Waiting for you', 'ui.toldSeen': 'Told and seen',
  'ui.step.category': 'Category', 'ui.step.target': 'Project or trip', 'ui.step.quote': 'Quote', 'ui.step.amount': 'Amount', 'ui.step.review': 'Review', 'ui.whoApproves': 'Who will approve',
  'ui.totalCommitment': 'Total commitment, full term', 'ui.summary': 'Summary', 'ui.requests': 'Requests', 'ui.search': 'Search or run a command', 'ui.signOut': 'Sign out',
  'ui.dashboard': 'Dashboard', 'ui.spendBy': 'Spend by', 'ui.spendMap': 'Living spend map', 'ui.trend': 'Trend, last six months', 'ui.inReview': 'In review', 'ui.approved': 'Approved', 'ui.paid': 'Paid',
  'ui.finance': 'Finance', 'ui.unpaid': 'Unpaid', 'ui.uploadInvoice': 'Upload invoice', 'ui.delegation': 'Delegation', 'ui.deputy': 'Deputy', 'ui.setDelegation': 'Set delegation', 'ui.auditTitle': 'Audit', 'ui.verifyChain': 'Verify hash chain', 'ui.exportCsv': 'Export CSV',
  'ui.admin': 'Admin', 'ui.policy': 'Policy', 'ui.categories': 'Categories', 'ui.users': 'Users and roles', 'ui.projectsTrips': 'Projects and trips', 'ui.reason': 'Reason', 'ui.yourDecision': 'Your decision',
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
  'ui.morningBrief': 'الملخص الصباحي', 'ui.newRequest': 'طلب جديد', 'ui.openApprovals': 'فتح الموافقات', 'ui.waitingForMe': 'بانتظاري', 'ui.myOpen': 'طلباتي المفتوحة', 'ui.overdue': 'متأخرة', 'ui.approvedWeek': 'معتمد هذا الأسبوع',
  'ui.allApprovals': 'كل الموافقات', 'ui.allRequests': 'كل الطلبات', 'ui.reject': 'رفض', 'ui.details': 'التفاصيل', 'ui.openRequest': 'فتح الطلب', 'ui.continue': 'متابعة', 'ui.back': 'رجوع', 'ui.cancel': 'إلغاء', 'ui.submit': 'تقديم للموافقة',
  'ui.overview': 'نظرة عامة', 'ui.revisions': 'المراجعات', 'ui.comments': 'التعليقات', 'ui.audit': 'التدقيق', 'ui.approvalRail': 'مسار الموافقة', 'ui.waitingForYou': 'بانتظارك', 'ui.toldSeen': 'الإشعار والاطلاع',
  'ui.step.category': 'الفئة', 'ui.step.target': 'المشروع أو الرحلة', 'ui.step.quote': 'عرض السعر', 'ui.step.amount': 'المبلغ', 'ui.step.review': 'المراجعة', 'ui.whoApproves': 'من سيعتمد',
  'ui.totalCommitment': 'إجمالي الالتزام طوال المدة', 'ui.summary': 'الملخص', 'ui.requests': 'الطلبات', 'ui.search': 'ابحث أو نفّذ أمراً', 'ui.signOut': 'تسجيل الخروج',
  'ui.dashboard': 'لوحة المتابعة', 'ui.spendBy': 'الإنفاق حسب', 'ui.spendMap': 'خريطة الإنفاق الحية', 'ui.trend': 'الاتجاه خلال ستة أشهر', 'ui.inReview': 'قيد المراجعة', 'ui.approved': 'معتمد', 'ui.paid': 'مدفوع',
  'ui.finance': 'المالية', 'ui.unpaid': 'غير مدفوع', 'ui.uploadInvoice': 'رفع فاتورة', 'ui.delegation': 'التفويض', 'ui.deputy': 'النائب', 'ui.setDelegation': 'تعيين التفويض', 'ui.auditTitle': 'التدقيق', 'ui.verifyChain': 'التحقق من سلسلة التجزئة', 'ui.exportCsv': 'تصدير CSV',
  'ui.admin': 'الإدارة', 'ui.policy': 'السياسة', 'ui.categories': 'الفئات', 'ui.users': 'المستخدمون والأدوار', 'ui.projectsTrips': 'المشاريع والرحلات', 'ui.reason': 'السبب', 'ui.yourDecision': 'قرارك',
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
