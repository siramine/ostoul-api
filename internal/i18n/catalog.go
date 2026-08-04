package i18n

import "strings"

// ReportAction localizes a single English action-summary line for executive reports.
func ReportAction(locale, en string) string {
	switch locale {
	case "fr":
		switch {
		case strings.Contains(en, "vehicles are stale or offline"):
			return strings.Replace(en, "vehicles are stale or offline", "véhicules sont périmés ou hors ligne", 1)
		case strings.Contains(en, "late stops need attention"):
			return strings.Replace(en, "late stops need attention", "arrêts en retard nécessitent une attention", 1)
		case strings.Contains(en, "open maintenance work orders"):
			return strings.Replace(en, "open maintenance work orders", "ordres de maintenance ouverts", 1)
		case en == "No critical actions — fleet looks healthy":
			return "Aucune action critique — la flotte semble en bon état"
		default:
			return en
		}
	case "ar":
		switch {
		case strings.Contains(en, "vehicles are stale or offline"):
			return strings.Replace(en, "vehicles are stale or offline", "مركبات قديمة البيانات أو غير متصلة", 1)
		case strings.Contains(en, "late stops need attention"):
			return strings.Replace(en, "late stops need attention", "توقفات متأخرة تحتاج إلى متابعة", 1)
		case strings.Contains(en, "open maintenance work orders"):
			return strings.Replace(en, "open maintenance work orders", "أوامر صيانة مفتوحة", 1)
		case en == "No critical actions — fleet looks healthy":
			return "لا إجراءات حرجة — الأسطول يبدو في حالة جيدة"
		default:
			return en
		}
	default:
		return en
	}
}

// LocalizeReportActions maps English action lines to the report locale.
func LocalizeReportActions(locale string, items []string) []string {
	if locale != "fr" && locale != "ar" {
		return items
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		out = append(out, ReportAction(locale, item))
	}
	return out
}
