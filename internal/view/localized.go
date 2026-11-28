package view

import (
	"context"
	"filmmash/internal/i18n"
	htmltemplate "html/template"
	"path"
	texttemplate "text/template"
)

type Localized[T any] map[i18n.Lang]T

func (l Localized[T]) For(ctx context.Context) T {
	return l[i18n.FromContext(ctx)]
}

func htmlPages(files ...string) Localized[*htmltemplate.Template] {
	pages := Localized[*htmltemplate.Template]{}
	for _, lang := range i18n.Languages {
		t := htmltemplate.New(path.Base(files[0])).Funcs(i18n.Funcs(lang))
		pages[lang] = htmltemplate.Must(t.ParseFS(TemplatesFS, files...))
	}
	return pages
}

func textPages(files ...string) Localized[*texttemplate.Template] {
	pages := Localized[*texttemplate.Template]{}
	for _, lang := range i18n.Languages {
		t := texttemplate.New(path.Base(files[0])).Funcs(i18n.Funcs(lang))
		pages[lang] = texttemplate.Must(t.ParseFS(TemplatesFS, files...))
	}
	return pages
}
