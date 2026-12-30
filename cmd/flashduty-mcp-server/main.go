package main

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/spf13/viper"

	"github.com/flashcatcloud/flashduty-mcp-server/internal/flashduty"
	flashdutyPkg "github.com/flashcatcloud/flashduty-mcp-server/pkg/flashduty"
)

// These variables are set by the build process using ldflags.
var (
	version = "version"
	commit  = "commit"
	date    = "date"
)

var (
	rootCmd = &cobra.Command{
		Use:     "server",
		Short:   "Flashduty MCP Server",
		Long:    `A Flashduty MCP server that handles various incident management tools and resources.`,
		Version: fmt.Sprintf("Version: %s\nCommit: %s\nBuild Date: %s", version, commit, date),
	}

	stdioCmd = &cobra.Command{
		Use:   "stdio",
		Short: "Start stdio server",
		Long:  `Start a server that communicates via standard input/output streams using JSON-RPC messages.`,
		RunE: func(_ *cobra.Command, _ []string) error {
			appKey := viper.GetString("app_key")
			if appKey == "" {
				return errors.New("app key not provided: use --app-key flag or set FLASHDUTY_APP_KEY environment variable")
			}

			enabledToolsets, err := parseViperStringSlice("toolsets")
			if err != nil {
				return err
			}

			stdioServerConfig := flashduty.StdioServerConfig{
				Version:              version,
				BaseURL:              viper.GetString("base_url"),
				APPKey:               appKey,
				EnabledToolsets:      enabledToolsets,
				ReadOnly:             viper.GetBool("read-only"),
				OutputFormat:         viper.GetString("output-format"),
				ExportTranslations:   viper.GetBool("export-translations"),
				EnableCommandLogging: viper.GetBool("enable-command-logging"),
				LogFilePath:          viper.GetString("log-file"),
			}
			return flashduty.RunStdioServer(stdioServerConfig)
		},
	}

	httpCmd = &cobra.Command{
		Use:   "http",
		Short: "Start HTTP server",
		Long:  `Start a streamable HTTP server.`,
		RunE: func(_ *cobra.Command, _ []string) error {
			enabledToolsets, err := parseViperStringSlice("toolsets")
			if err != nil {
				return err
			}

			baseURLByHost, err := flashduty.ParseBaseURLByHost(viper.GetString("base-url-by-host"))
			if err != nil {
				return err
			}

			httpServerConfig := flashduty.HTTPServerConfig{
				Version:         version,
				Commit:          commit,
				Date:            date,
				BaseURL:         viper.GetString("base_url"),
				BaseURLByHost:   baseURLByHost,
				EnabledToolsets: enabledToolsets,
				ReadOnly:        viper.GetBool("read-only"),
				Port:            viper.GetString("port"),
				TrustProxy:      viper.GetBool("trust-proxy"),
				OutputFormat:    viper.GetString("output-format"),
				LogFilePath:     viper.GetString("log-file"),
			}
			return flashduty.RunHTTPServer(httpServerConfig)
		},
	}
)

// parseViperStringSlice handles Viper's comma-separated string vs []string behavior for flags and env vars.
// https://github.com/spf13/viper/issues/380
func parseViperStringSlice(key string) ([]string, error) {
	if !viper.IsSet(key) {
		return nil, nil
	}
	val := viper.Get(key)
	switch typed := val.(type) {
	case string:
		if strings.TrimSpace(typed) == "" {
			return nil, nil
		}
		return strings.Split(typed, ","), nil
	case []string:
		return typed, nil
	default:
		return nil, fmt.Errorf("failed to parse %q: unexpected type %T", key, val)
	}
}

func init() {
	cobra.OnInitialize(initConfig)
	rootCmd.SetGlobalNormalizationFunc(wordSepNormalizeFunc)
	rootCmd.SetVersionTemplate("{{.Short}}\n{{.Version}}\n")

	// Add global flags that will be shared by all commands
	rootCmd.PersistentFlags().String("app-key", "", "Flashduty APP key (can also be set via FLASHDUTY_APP_KEY environment variable)")
	rootCmd.PersistentFlags().StringSlice("toolsets", flashdutyPkg.DefaultTools, "Comma-separated toolsets to expose: core (the curated tools, the default; all is the same), full (every tool), a product (oncall, monitors, rum, ai-sre, platform), or a domain (oncall-incidents, ...). In http mode it limits what a connection can select with ?toolsets=, and every toolset is available when it is unset")
	rootCmd.PersistentFlags().Bool("read-only", false, "Restrict the server to read-only operations")
	rootCmd.PersistentFlags().String("output-format", "json", "Output format for tool results: json (default) or toon (Token-Oriented Object Notation for reduced token usage)")
	rootCmd.PersistentFlags().String("log-file", "", "Path to log file")
	rootCmd.PersistentFlags().Bool("enable-command-logging", false, "When enabled, the server will log all command requests and responses to the log file")
	rootCmd.PersistentFlags().Bool("export-translations", false, "Save translations to a JSON file")
	rootCmd.PersistentFlags().String("base-url", "https://api.flashcat.cloud", "Specify the Flashduty API base URL")

	// Add flags for http command
	httpCmd.Flags().String("port", "11310", "Port to listen on")
	httpCmd.Flags().Bool("trust-proxy", false, "Trust X-Forwarded-Host and X-Forwarded-Proto headers from a reverse proxy when building OAuth metadata URLs")
	httpCmd.Flags().String("base-url-by-host", "", "Comma-separated host=url pairs mapping incoming HTTP Host values to Flashduty API base URLs (e.g. mcp.example.com=https://api.example.com)")

	// Bind flag to viper
	_ = viper.BindPFlag("app_key", rootCmd.PersistentFlags().Lookup("app-key"))
	_ = viper.BindPFlag("toolsets", rootCmd.PersistentFlags().Lookup("toolsets"))
	_ = viper.BindPFlag("read-only", rootCmd.PersistentFlags().Lookup("read-only"))
	_ = viper.BindPFlag("output-format", rootCmd.PersistentFlags().Lookup("output-format"))
	_ = viper.BindPFlag("log-file", rootCmd.PersistentFlags().Lookup("log-file"))
	_ = viper.BindPFlag("enable-command-logging", rootCmd.PersistentFlags().Lookup("enable-command-logging"))
	_ = viper.BindPFlag("export-translations", rootCmd.PersistentFlags().Lookup("export-translations"))
	_ = viper.BindPFlag("base_url", rootCmd.PersistentFlags().Lookup("base-url"))
	_ = viper.BindPFlag("port", httpCmd.Flags().Lookup("port"))
	_ = viper.BindPFlag("trust-proxy", httpCmd.Flags().Lookup("trust-proxy"))
	_ = viper.BindPFlag("base-url-by-host", httpCmd.Flags().Lookup("base-url-by-host"))

	// Add subcommands
	rootCmd.AddCommand(stdioCmd)
	rootCmd.AddCommand(httpCmd)
}

func initConfig() {
	// Initialize Viper configuration
	viper.SetEnvPrefix("flashduty")
	viper.AutomaticEnv()
	viper.SetEnvKeyReplacer(strings.NewReplacer("-", "_"))
}

func main() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "%s\n", flashduty.RedactAppKey(err.Error()))
		os.Exit(1)
	}
}

func wordSepNormalizeFunc(f *pflag.FlagSet, name string) pflag.NormalizedName {
	from := []string{"_"}
	to := "-"
	for _, sep := range from {
		name = strings.ReplaceAll(name, sep, to)
	}
	return pflag.NormalizedName(name)
}
