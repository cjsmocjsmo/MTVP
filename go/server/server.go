package server

import (
	"log"
	"net/http"
	"os"
	"strings"

	_ "github.com/mattn/go-sqlite3"

	"mtvp/setup"
)

func staticFileHandler(prefix, dir string) http.Handler {
	log.Printf("[staticFileHandler] Initializing for prefix: '%s', dir: '%s'", prefix, dir)
	fs := http.FileServer(http.Dir(dir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.Printf("[staticFileHandler] Incoming request: Method=%s, URL=%s, RemoteAddr=%s, UserAgent=%s", r.Method, r.URL.Path, r.RemoteAddr, r.UserAgent())
		relPath := strings.TrimPrefix(r.URL.Path, prefix)
		filePath := dir
		if !strings.HasSuffix(dir, "/") && relPath != "" {
			filePath += "/"
		}
		filePath += relPath
		log.Printf("[staticFileHandler] Mapped URL '%s' to file path '%s'", r.URL.Path, filePath)
		fileInfo, err := os.Stat(filePath)
		if err != nil {
			log.Printf("[staticFileHandler] File not found or error: %v", err)
		} else {
			log.Printf("[staticFileHandler] File exists: %s (size: %d bytes, mode: %s)", filePath, fileInfo.Size(), fileInfo.Mode())
		}
		fs.ServeHTTP(w, r)
		log.Printf("[staticFileHandler] Finished serving: %s", r.URL.Path)
	})
}

func StartServer() {

	dbPath := os.Getenv("MTVGO_DB_PATH")
	db, err := setup.OpenDB(dbPath)
	if err != nil {
		log.Fatal("Failed to open DB:", err)
	}
	defer db.Close()

	// Pre-warm the NASA APOD cache so the first page load always has data
	log.Println("[StartServer] Pre-fetching NASA APOD data...")
	if _, nasaErr := FetchNASAData(db); nasaErr != nil {
		log.Println("[StartServer] NASA pre-fetch failed (will retry on first request):", nasaErr)
	} else {
		log.Println("[StartServer] NASA APOD pre-fetch succeeded.")
	}

	log.Println("[StartServer] Creating static file handler for /static/ route (using http.StripPrefix)")
	staticDir := "./static/"
	absStaticDir, err := os.Getwd()
	if err == nil {
		absStaticDir = absStaticDir + "/static"
	} else {
		absStaticDir = staticDir
	}
	log.Printf("[StartServer] Using static directory: %s", absStaticDir)
	handler := http.StripPrefix("/static/", http.FileServer(http.Dir(staticDir)))
	http.Handle("/static/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.Printf("[staticFileHandler] Incoming request: Method=%s, URL=%s, RemoteAddr=%s, UserAgent=%s", r.Method, r.URL.Path, r.RemoteAddr, r.UserAgent())
		relPath := strings.TrimPrefix(r.URL.Path, "/static/")
		filePath := staticDir
		if !strings.HasSuffix(staticDir, "/") && relPath != "" {
			filePath += "/"
		}
		filePath += relPath
		log.Printf("[staticFileHandler] Mapped URL '%s' to file path '%s'", r.URL.Path, filePath)
		fileInfo, err := os.Stat(filePath)
		if err != nil {
			log.Printf("[staticFileHandler] File not found or error: %v", err)
		} else {
			log.Printf("[staticFileHandler] File exists: %s (size: %d bytes, mode: %s)", filePath, fileInfo.Size(), fileInfo.Mode())
		}
		handler.ServeHTTP(w, r)
		log.Printf("[staticFileHandler] Finished serving: %s", r.URL.Path)
	}))
	log.Println("[StartServer] Static file handler registered for /static/")

	// Serve movie thumbnails from /usr/share/MTV/gothumbnails/ at /thumbnails
	movThumbPath := os.Getenv("MTVGO_THUMBNAIL_PATH")
	http.Handle("/thumbnails/", http.StripPrefix("/thumbnails/", http.FileServer(http.Dir(movThumbPath))))
	log.Println("[StartServer] File server registered for /thumbnails ->", movThumbPath)

	// Serve TV thumbnails from /usr/share/MTV/gotvthumbnails/ at /tvthumbnails
	tvThumbPath := os.Getenv("MTVGO_TV_THUMBNAIL_PATH")
	http.Handle("/tvthumbnails/", http.StripPrefix("/tvthumbnails/", http.FileServer(http.Dir(tvThumbPath))))
	log.Println("[StartServer] File server registered for /tvthumbnails ->", tvThumbPath)

	http.HandleFunc("/movsearch", MovSearchHandler(db))
	http.HandleFunc("/tvsearch", TVSearchHandler(db))
	http.HandleFunc("/ws", WSHandler(db))
	http.HandleFunc("/update", UpdateHandler(db))
	http.HandleFunc("/movupdate", MovUpdateHandler(db))
	http.HandleFunc("/tvupdate", TVUpdateHandler(db))
	http.HandleFunc("/radar", RadarPageHandler(db))
	http.HandleFunc("/api/weather", WeatherAPIHandler(db))
	http.HandleFunc("/health/perf", PerfHealthHandler(db))

	http.HandleFunc("/", HomePageHandler(db))
	http.HandleFunc("/mainmoviepage", MainMoviePageHandler())
	http.HandleFunc("/maintvpage", MainTVPageHandler(db))
	http.HandleFunc("/action", ActionPageHandler(db))
	http.HandleFunc("/arnold", ArnoldPageHandler(db))
	http.HandleFunc("/avatar", AvatarPageHandler(db))
	http.HandleFunc("/brucelee", BruceLeePageHandler(db))
	http.HandleFunc("/brucewillis", BruceWillisPageHandler(db))
	http.HandleFunc("/buzz", BuzzPageHandler(db))
	http.HandleFunc("/cartoons", CartoonsPageHandler(db))
	http.HandleFunc("/charliebrown", CharlieBrownPageHandler(db))
	http.HandleFunc("/cheechandchong", CheechAndChongPageHandler(db))
	http.HandleFunc("/chucknorris", ChuckNorrisPageHandler(db))
	http.HandleFunc("/christmas", ChristmasPageHandler(db))
	http.HandleFunc("/clinteastwood", ClintEastwoodPageHandler(db))
	http.HandleFunc("/comedy", ComedyPageHandler(db))
	http.HandleFunc("/documentary", DocumentaryPageHandler(db))
	http.HandleFunc("/drama", DramaPageHandler(db))
	http.HandleFunc("/fantasy", FantasyPageHandler(db))
	http.HandleFunc("/ghostbusters", GhostBustersPageHandler(db))
	http.HandleFunc("/godzilla", GodzillaPageHandler(db))
	http.HandleFunc("/harrisonford", HarrisonFordPageHandler(db))
	http.HandleFunc("/harrypotter", HarryPotterPageHandler(db))
	http.HandleFunc("/hellboy", HellboyPageHandler(db))
	http.HandleFunc("/homevids", HomeVidsPageHandler(db))
	http.HandleFunc("/indianajones", IndianaJonesPageHandler(db))
	http.HandleFunc("/jamesbond", JamesBondPageHandler(db))
	http.HandleFunc("/johnwayne", JohnWaynePageHandler(db))
	http.HandleFunc("/johnwick", JohnWickPageHandler(db))
	http.HandleFunc("/jurassicpark", JurassicParkPageHandler(db))
	http.HandleFunc("/kevincostner", KevinCostnerPageHandler(db))
	http.HandleFunc("/kingsman", KingsmanPageHandler(db))
	http.HandleFunc("/lego", LegoPageHandler(db))
	http.HandleFunc("/meninblack", MenInBlackPageHandler(db))
	http.HandleFunc("/minions", MinionsPageHandler(db))
	http.HandleFunc("/misc", MiscPageHandler(db))
	http.HandleFunc("/mummy", MummyPageHandler(db))
	http.HandleFunc("/musicvids", MusicVidsPageHandler(db))
	http.HandleFunc("/nature", NaturePageHandler(db))
	http.HandleFunc("/nicolascage", NicolasCagePageHandler(db))
	http.HandleFunc("/oldies", OldiesPageHandler(db))
	http.HandleFunc("/pandas", PandasPageHandler(db))
	http.HandleFunc("/pirates", PiratesPageHandler(db))
	http.HandleFunc("/predator", PredatorPageHandler(db))
	http.HandleFunc("/riddick", RiddickPageHandler(db))
	http.HandleFunc("/scifi", SciFiPageHandler(db))
	http.HandleFunc("/science", SciencePageHandler(db))
	http.HandleFunc("/spiderman", SpiderManPageHandler(db))
	http.HandleFunc("/starwars", StarWarsPageHandler(db))
	http.HandleFunc("/stalone", StalonePageHandler(db))
	http.HandleFunc("/statham", StathamPageHandler(db))
	http.HandleFunc("/startrek", StarTrekPageHandler(db))
	http.HandleFunc("/stooges", StoogesPageHandler(db))
	http.HandleFunc("/superheros", SuperHerosPageHandler(db))
	http.HandleFunc("/superman", SuperManPageHandler(db))
	http.HandleFunc("/thehungergames", TheHungerGamesPageHandler(db))
	http.HandleFunc("/therock", TheRockPageHandler(db))
	http.HandleFunc("/tinkerbell", TinkerbellPageHandler(db))
	http.HandleFunc("/tomcruize", TomCruizePageHandler(db))
	http.HandleFunc("/tremors", TremorsPageHandler(db))
	http.HandleFunc("/transformers", TransformersPageHandler(db))
	http.HandleFunc("/trolls", TrollsPageHandler(db))
	http.HandleFunc("/vandam", VandamPageHandler(db))
	http.HandleFunc("/xmen", XmenPageHandler(db))
	// Register TV show pages
	http.HandleFunc("/tvactionpage", TVActionPageHandler())
	http.HandleFunc("/tvactiondarkwinds", TVDarkWindsPageHandler(db))
	http.HandleFunc("/tvactionmobland", TVMoblandPageHandler(db))
	http.HandleFunc("/tvactionshogun", TVShogunPageHandler(db))
	http.HandleFunc("/tvactionthecontinental", TVTheContinentalPageHandler(db))

	http.HandleFunc("/tvcartoonspage", TVCartoonsPageHandler())
	http.HandleFunc("/tvcartoonsmastersoftheuniverse", TVMastersOfTheUniversePageHandler(db))
	http.HandleFunc("/tvcartoonsflintstones", TVFlintstonesPageHandler(db))
	http.HandleFunc("/tvcartoonsjetsons", TVJetsonsPageHandler(db))
	http.HandleFunc("/tvcartoonsjonnyquest", TVJonnyQuestPageHandler(db))
	http.HandleFunc("/tvcartoonsspidernoir", TVSpiderNoirPageHandler(db))
	http.HandleFunc("/tvcartoonsxmen97", TVXMen97PageHandler(db))

	http.HandleFunc("/tvcomedypage", TVComedyPageHandler())
	http.HandleFunc("/tvcomedydmvpage", TVDMVPageHandler(db))
	http.HandleFunc("/tvcomedyfubarpage", TVFubarPageHandler(db))
	http.HandleFunc("/tvcomedydeadlochpage", TVDeadlochPageHandler(db))

	http.HandleFunc("/tvfantasypage", TVFantasyPageHandler())
	http.HandleFunc("/tvfantasylordoftherings", TVLordOfTheRingsPageHandler(db))
	http.HandleFunc("/tvfantasyhouseofthedragon", TVHouseOfTheDragonPageHandler(db))
	http.HandleFunc("/tvfantasypercyjacksonandtheolympians", TVPercyJacksonAndTheOlympiansPageHandler(db))
	http.HandleFunc("/tvfantasywednesday", TVWednesdayPageHandler(db))
	http.HandleFunc("/tvfantasywheeloftime", TVWheelOfTimePageHandler(db))

	http.HandleFunc("/tvmcupage", TVMCUPageHandler())
	http.HandleFunc("/tvfalconandthewintersoldier", TVFalconAndTheWinterSoldierPageHandler(db))
	http.HandleFunc("/tvhawkeye", TVHawkeyePageHandler(db))
	http.HandleFunc("/tviamgroot", TVIAmGrootPageHandler(db))
	http.HandleFunc("/tvironheart", TVIronHeartPageHandler(db))
	http.HandleFunc("/tvloki", TVLokiPageHandler(db))
	http.HandleFunc("/tvmoonknight", TVMoonKnightPageHandler(db))
	http.HandleFunc("/tvsecretinvasion", TVSecretInvasionPageHandler(db))
	http.HandleFunc("/tvshehulk", TVSheHulkPageHandler(db))
	http.HandleFunc("/tvwandavision", TVWandaVisionPageHandler(db))
	http.HandleFunc("/tvwonderman", TVWonderManPageHandler(db))
	http.HandleFunc("/tvvisionquest", TVVisionQuestPageHandler(db))

	http.HandleFunc("/tvncispage", TVNCISPageHandler())
	http.HandleFunc("/tvncishawaii", TVNCISHawaiiPageHandler(db))
	http.HandleFunc("/tvncisneworleans", TVNCISNewOrleansPageHandler(db))
	http.HandleFunc("/tvncisla", TVNCISLAPageHandler(db))
	http.HandleFunc("/tvncisorigings", TVNCISOriginsPageHandler(db))
	http.HandleFunc("/tvncisncis", TVNCISNCISPageHandler(db))
	http.HandleFunc("/tvncissydney", TVNCISSydneyPageHandler(db))
	http.HandleFunc("/tvncistoniandziva", TVNCISTonyAndZivaPageHandler(db))
	http.HandleFunc("/tvncisnewyork", TVNCISNewYorkPageHandler(db))

	http.HandleFunc("/tvsciencepage", TVSciencePageHandler())
	http.HandleFunc("/tvsciencecolumbia", TVColumbiaPageHandler(db))
	http.HandleFunc("/tvscienceforgedinfire", TVForgedInFirePageHandler(db))
	http.HandleFunc("/tvsciencepersonofinterest", TVPersonOfInterestPageHandler(db))
	http.HandleFunc("/tvscienceprehistoricplanet", TVPreHistoricPlanetPageHandler(db))
	http.HandleFunc("/tvsciencethepitt", TVThePittPageHandler(db))

	http.HandleFunc("/tvscifipage", TVSciFiPageHandler())
	http.HandleFunc("/tvscifialteredcarbon", TVAlteredCarbonPageHandler(db))
	http.HandleFunc("/tvscificowboybebop", TVCowboyBebopPageHandler(db))
	http.HandleFunc("/tvscififallout", TVFalloutPageHandler(db))
	http.HandleFunc("/tvscififorallmankind", TVForAllMankindPageHandler(db))
	http.HandleFunc("/tvscifistarcity", TVStarCityPageHandler(db))
	http.HandleFunc("/tvscififoundation", TVFoundationPageHandler(db))
	http.HandleFunc("/tvscifihalo", TVHaloPageHandler(db))
	http.HandleFunc("/tvscifilostinspace", TVLostInSpacePageHandler(db))
	http.HandleFunc("/tvscifimonarchlegacyofmonsters", TVMonarchLegacyOfMonstersPageHandler(db))
	http.HandleFunc("/tvscifinightsky", TVNightSkyPageHandler(db))
	http.HandleFunc("/tvscifiorville", TVOrvillePageHandler(db))
	http.HandleFunc("/tvscifiraisedbywolves", TVRaisedByWolvesPageHandler(db))
	http.HandleFunc("/tvscifisilo", TVSiloPageHandler(db))
	http.HandleFunc("/tvscifilastofus", TVLastOfUsPageHandler(db))

	http.HandleFunc("/tvstartrekpage", TVStarTrekPageHandler())
	http.HandleFunc("/tvstartrekcontinues", TVStarTrekContinuesPageHandler(db))
	http.HandleFunc("/tvstartrekdeepspacenine", TVDeepSpaceNinePageHandler(db))
	http.HandleFunc("/tvstartrekdiscovery", TVDiscoveryPageHandler(db))
	http.HandleFunc("/tvstartrekenterprise", TVEnterprisePageHandler(db))
	http.HandleFunc("/tvstartreklowerdecks", TVLowerDecksPageHandler(db))
	http.HandleFunc("/tvstartrekpicard", TVPicardPageHandler(db))
	http.HandleFunc("/tvstartrekprodigy", TVProdigyPageHandler(db))
	http.HandleFunc("/tvstartrekstarfleetacademy", TVStarFleetAcademyPageHandler(db))
	http.HandleFunc("/tvstartrekstrangenewworlds", TVStrangeNewWorldsPageHandler(db))
	http.HandleFunc("/tvstartreksttv", TVSTTVPageHandler(db))
	http.HandleFunc("/tvstartrektng", TVTNGPageHandler(db))
	http.HandleFunc("/tvstartrekvoyager", TVVoyagerPageHandler(db))

	http.HandleFunc("/tvstarwarspage", TVStarWarsPageHandler())
	http.HandleFunc("/tvstarwarsacolyte", TVAcolytePageHandler(db))
	http.HandleFunc("/tvstarwarsahsoka", TVAhsokaPageHandler(db))
	http.HandleFunc("/tvstarwarsandor", TVAndorPageHandler(db))
	http.HandleFunc("/tvstarwarsbookofboobafett", TVBookOfBobafettPageHandler(db))
	http.HandleFunc("/tvstarwarsmandalorian", TVMandalorianPageHandler(db))
	http.HandleFunc("/tvstarwarsmaulshadowlord", TVMaulShadowLordPageHandler(db))
	http.HandleFunc("/tvstarwarsobiwankenobi", TVObiWanKenobiPageHandler(db))
	http.HandleFunc("/tvstarwarsskeletoncrew", TVSkeletonCrewPageHandler(db))
	http.HandleFunc("/tvstarwarstalesoftheempire", TVTalesOfTheEmpirePageHandler(db))
	http.HandleFunc("/tvstarwarstalesofthejedi", TVTalesOfTheJediPageHandler(db))
	http.HandleFunc("/tvstarwarstalesoftheunderworld", TVTalesOfTheUnderworldPageHandler(db))
	http.HandleFunc("/tvstarwarsthebadbatch", TVTheBadBatchPageHandler(db))
	http.HandleFunc("/tvstarwarsvisions", TVVisionsPageHandler(db))
	http.HandleFunc("/tvstarwarsrebels", TVStarWarsRebelsPageHandler(db))

	http.HandleFunc("/tvwesternspage", TVWesternsPageHandler())
	http.HandleFunc("/tvwestern1923", TV1923PageHandler(db))
	http.HandleFunc("/tvlittlehouseontheprairie", TVLittleHouseOnThePrairiePageHandler(db))
	
	http.HandleFunc("/tvactionbladerunner2099", TVBladeRunner2099PageHandler(db))

	wsAddr := os.Getenv("MTVGO_RAW_ADDR")
	go func() {
		var port = os.Getenv("MTVGO_SERVER_PORT")
		println(wsAddr + ":" + port)
		if err := http.ListenAndServe(wsAddr+":"+port, nil); err != nil {
			log.Fatal("WebSocket server error:", err)
		}
	}()

	// Block forever
	select {}
}
