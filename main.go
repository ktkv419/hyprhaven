package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
)

// version is injected at release time with -X main.version=<tag>.
var version = "dev"

var userAgent = "hyprhaven/" + version + " (+https://github.com/ktkv419/hyprhaven)"

type options struct {
	interval    time.Duration
	pageLimit   int
	page        int
	noRepeat    int
	sorting     string
	order       string
	topRange    string
	categories  string
	query       string
	purity      string
	apiKey      string
	atLeast     string
	resolutions string
	ratios      string
	colors      string
	seed        string
	ids         string
	once        bool
	notify      bool
}

func main() {
	log.SetPrefix("hyprhaven: ")
	setupLogging()
	if err := run(os.Args[1:]); err != nil {
		log.Print(err)
		os.Exit(1)
	}
}

func run(args []string) error {
	opts, err := parseFlags(args)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	log.Printf("hyprhaven %s (%s/%s, pid %d)", version, runtime.GOOS, runtime.GOARCH, os.Getpid())
	if dir, err := dataDir(); err != nil {
		log.Printf("warning: data directory unavailable: %v", err)
	} else {
		log.Printf("data directory: %s", dir)
		log.Printf("log file: %s", filepath.Join(dir, logFileName))
	}
	log.Printf("environment: %s", platformDetails())
	log.Printf("settings: %s", describeOptions(opts))

	if lock, err := acquireInstanceLock(); err != nil {
		if errors.Is(err, errInstanceRunning) {
			return err
		}
		log.Printf("warning: single-instance lock unavailable: %v", err)
	} else {
		defer lock.Release()
		log.Printf("single-instance lock acquired")
	}

	client := newWallhavenClient(newHTTPClient(), opts.apiKey)
	params := searchParams{
		Sorting:     opts.sorting,
		Order:       opts.order,
		TopRange:    opts.topRange,
		Categories:  opts.categories,
		Query:       opts.query,
		Purity:      opts.purity,
		AtLeast:     opts.atLeast,
		Resolutions: opts.resolutions,
		Ratios:      opts.ratios,
		Colors:      opts.colors,
		Seed:        opts.seed,
	}

	historyPath := ""
	if opts.noRepeat > 0 {
		if dir, err := dataDir(); err != nil {
			log.Printf("warning: wallpaper history will not persist: %v", err)
		} else {
			historyPath = filepath.Join(dir, "history.json")
		}
	}
	used, err := loadUsedWallpapers(historyPath, opts.noRepeat)
	if err != nil {
		log.Printf("warning: %v; starting with an empty history", err)
	}
	log.Printf("no-repeat history: %d id(s) remembered, window %d", len(used.ids), opts.noRepeat)

	notifier := newNotifier(opts.notify)

	for {
		err := cycle(ctx, client, params, opts, used)
		if ctx.Err() != nil {
			log.Print("shutting down")
			return nil
		}
		if err != nil {
			if opts.once {
				notifier.failure(err)
				return err
			}
			log.Printf("error: %v", err)
			notifier.failure(err)
		} else {
			notifier.success()
		}
		if opts.once {
			return nil
		}

		log.Printf("next wallpaper in %s", opts.interval)
		select {
		case <-ctx.Done():
			log.Print("shutting down")
			return nil
		case <-time.After(opts.interval):
		}
	}
}

func cycle(ctx context.Context, client *wallhavenClient, params searchParams, opts options, used *usedWallpapers) error {
	started := time.Now()

	info, err := client.pickWallpaper(ctx, params, opts.pageLimit, opts.page, opts.ids, used.contains)
	if err != nil {
		return fmt.Errorf("fetch wallpaper: %w", err)
	}
	if info.Resolution != "" {
		log.Printf("selected wallpaper %s (%s, %s)", info.ID, info.Resolution, info.FileType)
	} else {
		log.Printf("selected wallpaper %s", info.ID)
	}

	file, err := downloadWallpaper(ctx, client.http, info)
	if err != nil {
		return err
	}
	log.Printf("stored wallpaper at %s", file)

	applyStarted := time.Now()
	if err := applyWallpaper(file); err != nil {
		return err
	}
	log.Printf("desktop updated in %s", time.Since(applyStarted).Round(time.Millisecond))

	cleanupWallpapers(filepath.Dir(file), file)
	log.Printf("wallpaper set (cycle took %s)", time.Since(started).Round(time.Millisecond))
	if err := used.add(info.ID); err != nil {
		log.Printf("warning: save wallpaper history: %v", err)
	}
	return nil
}

func parseFlags(args []string) (options, error) {
	var opts options

	fs := flag.NewFlagSet("hyprhaven", flag.ContinueOnError)
	fs.SetOutput(logWriter)
	fs.Usage = func() {
		fmt.Fprintf(fs.Output(), "Usage: %s [options]\n\nOptions:\n", fs.Name())
		fs.PrintDefaults()
		if dir, err := dataDir(); err == nil {
			fmt.Fprintf(fs.Output(), "\nLogs are written to %s\n", filepath.Join(dir, logFileName))
		}
	}

	interval := fs.Int("t", 15, "minutes between wallpaper changes")
	pageLimit := fs.Int("pq", 5, "maximum search page to pick a random wallpaper from")
	page := fs.Int("page", 0, "exact search page to use (0 picks a random page up to -pq)")
	noRepeat := fs.Int("norepeat", 5, "remember the last N wallpaper IDs and skip them (0 disables)")
	sorting := fs.String("s", "favorites", "sorting: date_added, relevance, random, views, favorites, toplist")
	order := fs.String("o", "desc", "sorting order: desc, asc")
	topRange := fs.String("tr", "1M", "toplist time range when -s toplist: 1d, 3d, 1w, 1M, 3M, 6M, 1y")
	categories := fs.String("c", "111", "categories: general, anime, people (e.g. 111 or general,anime)")
	query := fs.String("q", "", "search query")
	purity := fs.String("p", "100", "purity: sfw, sketchy, nsfw (e.g. 100, 110, 111 or sfw,sketchy)")
	apiKey := fs.String("apikey", "", "wallhaven API key (required for NSFW and some sorting modes)")
	atLeast := fs.String("sz", "1920x1080", "minimum resolution (e.g. 1920x1080)")
	resolutions := fs.String("res", "", "exact resolutions to allow, comma-separated; overrides -sz (e.g. 1920x1080,2560x1440)")
	ratios := fs.String("r", "landscape", "ratios: landscape, portrait, all, or WxH (e.g. 16x9)")
	colors := fs.String("color", "", "color filter from the wallhaven palette, comma-separated hex (e.g. 990000,000000)")
	seed := fs.String("seed", "", "random seed for -s random (six letters or digits)")
	ids := fs.String("id", "", "comma-separated wallpaper IDs (e.g. 45p3m5,1p6d79)")
	once := fs.Bool("once", false, "set one wallpaper and exit")
	notify := fs.Bool("notify", true, "show a desktop notification when a wallpaper update fails")

	if err := fs.Parse(args); err != nil {
		return options{}, err
	}
	if fs.NArg() > 0 {
		return options{}, fmt.Errorf("unexpected arguments: %s", strings.Join(fs.Args(), " "))
	}
	if *interval < 0 {
		return options{}, errors.New("-t must not be negative")
	}
	if *page < 0 {
		return options{}, errors.New("-page must not be negative")
	}
	if *noRepeat < 0 {
		return options{}, errors.New("-norepeat must not be negative")
	}

	sortingValue, err := normalizeSorting(*sorting)
	if err != nil {
		return options{}, err
	}
	orderValue, err := normalizeOrder(*order)
	if err != nil {
		return options{}, err
	}
	topRangeValue, err := normalizeTopRange(*topRange)
	if err != nil {
		return options{}, err
	}
	categoriesValue, err := normalizeBits(*categories, categoryNames)
	if err != nil {
		return options{}, err
	}
	purityValue, err := normalizeBits(*purity, purityNames)
	if err != nil {
		return options{}, err
	}
	purityValue = sanitizePurity(purityValue, *apiKey)
	if purityValue == "000" {
		if *apiKey == "" {
			return options{}, errors.New("NSFW is the only purity selected, which requires -apikey")
		}
		return options{}, errors.New("no purity selected: enable at least one of sfw, sketchy, nsfw")
	}

	atLeastValue := ""
	if strings.TrimSpace(*atLeast) != "" {
		if atLeastValue, err = normalizeDimensions(*atLeast); err != nil {
			return options{}, err
		}
	}
	resolutionsValue, err := normalizeResolutions(*resolutions)
	if err != nil {
		return options{}, err
	}
	ratiosValue, err := normalizeRatios(*ratios)
	if err != nil {
		return options{}, err
	}
	colorsValue, err := normalizeColors(*colors)
	if err != nil {
		return options{}, err
	}
	seedValue, err := normalizeSeed(*seed)
	if err != nil {
		return options{}, err
	}
	if seedValue != "" && sortingValue != "random" {
		return options{}, errors.New("-seed requires -s random")
	}

	opts = options{
		interval:    time.Duration(*interval) * time.Minute,
		pageLimit:   *pageLimit,
		page:        *page,
		noRepeat:    *noRepeat,
		sorting:     sortingValue,
		order:       orderValue,
		topRange:    topRangeValue,
		categories:  categoriesValue,
		query:       *query,
		purity:      purityValue,
		apiKey:      *apiKey,
		atLeast:     atLeastValue,
		resolutions: resolutionsValue,
		ratios:      ratiosValue,
		colors:      colorsValue,
		seed:        seedValue,
		ids:         *ids,
		once:        *once,
		notify:      *notify,
	}
	if opts.pageLimit < 1 {
		opts.pageLimit = 1
	}
	return opts, nil
}
