package tmdb

type Movie struct {
	ImdbId      string  `json:"imdb_id"`
	Id          int     `json:"id"`
	Title       string  `json:"title"`
	TitlePtBR   string  `json:"-"`
	ReleaseDate string  `json:"release_date"`
	PosterPath  string  `json:"poster_path"`
	VoteAverage float32 `json:"vote_average"`
	Popularity  float32 `json:"popularity"`
	Director    Director
	InCatalogue bool
}

type Director struct {
	Id   int
	Name string
}

type MovieCredits struct {
	Job  string `json:"job"`
	Name string `json:"name"`
	Id   int    `json:"id"`
}

type CreditsResponse struct {
	Crew []MovieCredits `json:"crew"`
}

type Translation struct {
	Language string `json:"iso_639_1"`
	Country  string `json:"iso_3166_1"`
	Data     struct {
		Title string `json:"title"`
	} `json:"data"`
}

type TranslationsResponse struct {
	Translations []Translation `json:"translations"`
}

type TmdbStandardResponse struct {
	Page         int     `json:"page"`
	TotalPages   int     `json:"total_pages"`
	TotalResults int     `json:"total_results"`
	Results      []Movie `json:"results"`
}

type SearchFilmParams struct {
	Query        string `json:"query"`
	IncludeAdult bool   `json:"include_adult"`
	Language     string `json:"language"`
	ReleseYear   string `json:"primary_release_year"`
	Page         int32  `json:"Page"`
	Region       string `json:"region"`
	Year         string `json:"year"`
}
