package view

import texttemplate "text/template"

var TemplateCache = make(map[string]Localized[*texttemplate.Template])

func init() {
	TemplateCache["filmPage"] = textPages(
		"template/base.html",
		"template/film.html",
	)
	TemplateCache["filmModal"] = textPages(
		"template/film_modal.html",
	)
	TemplateCache["filmVotes"] = textPages(
		"template/film_votes.html",
	)
	TemplateCache["duelPage"] = textPages(
		"template/base.html",
		"template/index.html",
		"template/duelCard.html",
		"template/filmCard.html",
	)
	TemplateCache["duelCard"] = textPages(
		"template/duelCard.html",
		"template/filmCard.html",
	)
	TemplateCache["filmListPage"] = textPages(
		"template/base.html",
		"template/filmList.html",
		"template/film_list_items.html",
		"template/film_list_item.html",
	)
	TemplateCache["filmListItems"] = textPages(
		"template/film_list_items.html",
		"template/film_list_item.html",
	)
	TemplateCache["filmSearchResults"] = textPages(
		"template/film_search_results.html",
		"template/film_list_item.html",
	)
	TemplateCache["adminDashboardPage"] = textPages(
		"template/base.html",
		"template/admin_dashboard.html",
		"template/admin_users.html",
	)
	TemplateCache["adminUsers"] = textPages(
		"template/admin_users.html",
	)
	TemplateCache["adminTmdbResults"] = textPages(
		"template/admin_tmdb_results.html",
	)
	TemplateCache["adminTmdbAddResult"] = textPages(
		"template/admin_tmdb_add_result.html",
	)
}
