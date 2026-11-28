package view

import "html/template"

var FreezeFrameDaily = template.Must(template.ParseFS(TemplatesFS,
	"template/base.html", "template/freeze_frame_daily.html"))
var FreezeFrameAccount = template.Must(template.ParseFS(TemplatesFS,
	"template/base.html", "template/freeze_frame_account.html"))
var FreezeFrameCuration = template.Must(template.ParseFS(TemplatesFS,
	"template/base.html", "template/freeze_frame_curation.html"))
var FreezeFrameFilm = template.Must(template.ParseFS(TemplatesFS,
	"template/base.html", "template/freeze_frame_film.html"))
var FreezeFrameSchedule = template.Must(template.ParseFS(TemplatesFS,
	"template/base.html", "template/freeze_frame_schedule.html"))
