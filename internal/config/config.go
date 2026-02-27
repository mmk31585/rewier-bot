package config

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	ListenAddr string
	DataDir    string

	GitLabBaseURL       string
	GitLabToken         string
	GitLabWebhookSecret string

	OpenRouterAPIKey  string
	OpenRouterBaseURL string
	OpenRouterModel   string

	MaxDiffChars int
	MaxFiles     int

	JobQueueSize int
	Workers      int

	DryRun bool

	RequestTimeout time.Duration
	ReviewTimeout  time.Duration

	SkipFileRegex *regexp.Regexp
}

func MustLoad() Config {
	cfg, err := Load()
	if err != nil {
		panic(err)
	}
	return cfg
}

func Load() (Config, error) {
	_ = loadDotEnv(".env")

	get := func(keys ...string) string {
		for _, key := range keys {
			v := strings.TrimSpace(os.Getenv(key))
			if v != "" {
				return v
			}
		}
		return ""
	}
	getDefault := func(v, def string) string {
		if v == "" {
			return def
		}
		return v
	}
	parseInt := func(s string, def int) int {
		if s == "" {
			return def
		}
		n, err := strconv.Atoi(s)
		if err != nil || n <= 0 {
			return def
		}
		return n
	}
	parseBool := func(s string, def bool) bool {
		if s == "" {
			return def
		}
		switch strings.ToLower(s) {
		case "1", "true", "yes", "y", "on":
			return true
		case "0", "false", "no", "n", "off":
			return false
		default:
			return def
		}
	}

	cfg := Config{
		ListenAddr: getDefault(get("LISTEN_ADDR", "ListenAddr"), ":8080"),
		DataDir:    getDefault(get("DATA_DIR", "DataDir"), "./data"),

		GitLabBaseURL: normalizeGitLabBaseURL(get("GITLAB_BASE_URL", "GitLabBaseURL")),
		GitLabToken:   get("GITLAB_TOKEN", "GitLabToken"),
		GitLabWebhookSecret: get(
			"GITLAB_WEBHOOK_SECRET",
			"GitLabWebhookSecret",
		),

		OpenRouterAPIKey: get("OPENROUTER_API_KEY", "OpenRouterAPIKey"),
		OpenRouterBaseURL: strings.TrimRight(
			getDefault(get("OPENROUTER_BASE_URL", "OpenRouterBaseURL"), "https://openrouter.ai/api/v1"),
			"/",
		),
		OpenRouterModel: get("OPENROUTER_MODEL", "OpenRouterModel"),

		MaxDiffChars: parseInt(get("MAX_DIFF_CHARS", "MaxDiffChars"), 24000),
		MaxFiles:     parseInt(get("MAX_FILES", "MaxFiles"), 40),

		JobQueueSize: parseInt(get("JOB_QUEUE_SIZE", "JobQueueSize"), 200),
		Workers:      parseInt(get("WORKERS", "Workers"), 2),

		DryRun: parseBool(get("DRY_RUN", "DryRun"), false),

		RequestTimeout: time.Duration(parseInt(get("REQUEST_TIMEOUT_SECONDS", "RequestTimeoutSeconds"), 20)) * time.Second,
		ReviewTimeout:  time.Duration(parseInt(get("REVIEW_TIMEOUT_SECONDS", "ReviewTimeoutSeconds"), 60)) * time.Second,
	}

	if cfg.GitLabBaseURL == "" || cfg.GitLabToken == "" || cfg.GitLabWebhookSecret == "" {
		return Config{}, errors.New("missing required env: GITLAB_BASE_URL, GITLAB_TOKEN, GITLAB_WEBHOOK_SECRET")
	}
	if cfg.OpenRouterAPIKey == "" || cfg.OpenRouterModel == "" {
		return Config{}, errors.New("missing required env: OPENROUTER_API_KEY, OPENROUTER_MODEL")
	}

	skipRe := getDefault(
		get("SKIP_FILE_REGEX", "SkipFileRegex"),
		`(?i)^(dist/|build/|vendor/|node_modules/|\.idea/|\.vscode/)|(^|/)(pnpm-lock\.yaml|package-lock\.json|yarn\.lock|go\.sum|go\.mod)$`,
	)
	rx, err := regexp.Compile(skipRe)
	if err != nil {
		return Config{}, fmt.Errorf("bad SKIP_FILE_REGEX: %w", err)
	}
	cfg.SkipFileRegex = rx

	return cfg, nil
}

func normalizeGitLabBaseURL(raw string) string {
	base := strings.TrimSpace(raw)
	base = strings.TrimRight(base, "/")
	if base == "" {
		return ""
	}
	if !strings.Contains(base, "://") {
		base = "http://" + base
	}
	if strings.HasSuffix(base, "/api/v4") {
		return base
	}
	// go-gitlab expects API base for self-hosted installations.
	return base + "/api/v4"
}

func loadDotEnv(path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}

	f, err := os.Open(abs)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "export ") {
			line = strings.TrimSpace(strings.TrimPrefix(line, "export "))
		}
		kv := strings.SplitN(line, "=", 2)
		if len(kv) != 2 {
			continue
		}
		key := strings.TrimSpace(kv[0])
		val := strings.TrimSpace(kv[1])
		val = strings.Trim(val, `"'`)
		if key == "" {
			continue
		}
		if _, exists := os.LookupEnv(key); exists {
			continue
		}
		_ = os.Setenv(key, val)
	}
	return sc.Err()
}
