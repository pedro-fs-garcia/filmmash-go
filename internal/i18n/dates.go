package i18n

import (
	"fmt"
	"time"
)

var ptMonths = [...]string{
	"janeiro", "fevereiro", "março", "abril", "maio", "junho",
	"julho", "agosto", "setembro", "outubro", "novembro", "dezembro",
}

var ptWeekdays = [...]string{"dom", "seg", "ter", "qua", "qui", "sex", "sáb"}

var dateStyles = map[Lang]map[string]func(time.Time) string{
	English: {
		"short":    func(t time.Time) string { return t.Format("2 Jan 2006") },
		"medium":   func(t time.Time) string { return t.Format("Jan 2, 2006") },
		"weekday":  func(t time.Time) string { return t.Format("Mon") },
		"dayMonth": func(t time.Time) string { return t.Format("January 2") },
	},
	Portuguese: {
		"short":    ptShort,
		"medium":   ptShort,
		"weekday":  func(t time.Time) string { return ptWeekdays[t.Weekday()] },
		"dayMonth": func(t time.Time) string { return fmt.Sprintf("%d de %s", t.Day(), ptMonths[t.Month()-1]) },
	},
}

func ptShort(t time.Time) string {
	return fmt.Sprintf("%d %s %d", t.Day(), ptMonths[t.Month()-1][:3], t.Year())
}

// FormatDate renders t in a named style: short, medium, weekday or dayMonth.
func FormatDate(lang Lang, style string, t time.Time) (string, error) {
	format, ok := dateStyles[lang][style]
	if !ok {
		return "", fmt.Errorf("unknown date style %q for %s", style, lang)
	}
	return format(t), nil
}
