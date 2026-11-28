package view

import "html/template"

var History = template.Must(template.ParseFS(TemplatesFS, "template/base.html", "template/history.html"))
