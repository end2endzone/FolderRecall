package main

// Generate [ProjectRoot]/versioninfo.json from the template and inject content of `[ProjectRoot]/VERSION` file.
//go:generate go run ../../prebuild.go --input=../../versioninfo-template.json --output=versioninfo.json

// Generate resource.syso which inject VersionInfo & app icon into the executable.
//go:generate goversioninfo versioninfo.json

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/end2endzone/FolderRecall/internal/age"
	"github.com/end2endzone/FolderRecall/internal/console"
	"github.com/end2endzone/FolderRecall/internal/recall"
	"github.com/end2endzone/FolderRecall/internal/spinner"
	"github.com/end2endzone/FolderRecall/internal/utils"
	"github.com/end2endzone/FolderRecall/internal/version"

	ole "github.com/go-ole/go-ole"
	// ole2 "github.com/go-ole/go-ole/oleutil"
	"github.com/jxeng/shortcut"

	"golang.org/x/sys/windows"
)

// Config holds all the command-line argument values
type Config struct {
	CommandCleanup   bool
	CommandExport    string
	CommandInstall   bool
	CommandUninstall bool
	CommandPrint     bool
	CommandMonitor   bool
	CommandRecall    bool
	AutoStart        bool
	AgeDuration      string
	DatabasePath     string
	Interval         int
	NoHeader         bool
	Tui              bool
	Verbose          bool
	Version          bool
	Help             bool
}

const DefaultInterval = 300
const InvalidInterval = 0

// File names of the shortcuts that start the monitoring.
const startupShortcutName = "FolderRecall.lnk"           // created in shell:startup by --autostart
const monitorShortcutName = "FolderRecall - Monitor.lnk" // created in the Start Menu, can be copied to shell:startup by the user

func main() {
	exitCode := run(os.Args[1:])

	// Did the application exit with an error code ?
	if exitCode != ExitCodeSuccess {
		// Let the user read the error if the console window is about to close.
		// Show a "Press a key to continue" message but only when the app
		// was started from outside an existing Command prompt or Terminal.
		// For example: when using an application shortcut in File Explorer, a shortcut in Start Menu or using the Run Dialog.
		console.PauseIfOwned()
	}

	// Single exit point of the application.
	os.Exit(int(exitCode))
}

func printHeader() {
	fmt.Fprintf(os.Stdout, "fldrecall - Snapshots or recalls your Windows File Explorer navigation history.\n")
}

func printVersion(verbose bool) {
	fmt.Fprintf(os.Stdout, "Version %s.\n", version.GetProductVersionString())

	if verbose {
		metadata := version.GetBuildMetadata()
		fmt.Fprintf(os.Stdout, "Build metadata:%s\n", metadata)
	}
}

func reportArgumentParsingError(format string, args ...any) {
	// Prefix the message with a clear "Error:" label
	fullFormat := "Error: " + format + "\n"

	// Print the formatted string directly to standard error
	fmt.Fprintf(os.Stderr, fullFormat, args...)
}

// hasArgument checks if a specific argument exists in the raw command-line arguments.
// The function also automatically checks with the `-` and `--` prefixes.
// For example,  hasArgument("version") returns true when `--version` is one of the arguments.
// Returns true when the given value is found. Returns false otherwise.
func hasArgument(value string) bool {
	// Loop through arguments, skipping the first one (program path)
	for _, arg := range os.Args[1:] {
		// Specific value
		if arg == value {
			// Found exact match
			return true
		}

		// Try the `-` and `--` prefixes
		if arg == "--"+value || arg == "-"+value {
			// Found exact match
			return true
		}
	}
	return false
}

// newAppFlagSet initializes the FlagSet and binds fields directly to the Config struct
func newAppFlagSet(cfg *Config) *flag.FlagSet {
	fs := flag.NewFlagSet("fldrecall", flag.ContinueOnError)

	// Bind string flags directly to the struct fields
	fs.BoolVar(&cfg.CommandCleanup, "cleanup", false, "|Cleanup the database nagivation history older than a duration string.")
	fs.StringVar(&cfg.CommandExport, "export", "", "<path>|Export the nagivation history to a json file.")
	fs.BoolVar(&cfg.CommandInstall, "install", false, "|Install the Start Menu shortcuts for this application.")
	fs.BoolVar(&cfg.AutoStart, "autostart", false, "|Used with --install. Also start monitoring with Windows by\ninstalling a shortcut in shell:startup directory.\nWindows Defender may quarantine the application.")
	fs.BoolVar(&cfg.CommandUninstall, "uninstall", false, "|Uninstall all shortcuts for this application such as in shell:startup directory.")
	fs.BoolVar(&cfg.CommandPrint, "print", false, "|Print the current list of directories in File Explorer.")
	fs.BoolVar(&cfg.CommandMonitor, "monitor", false, "|Monitor and log navigation history.")
	fs.BoolVar(&cfg.CommandRecall, "recall", false, "|Print latest snapshots and ask to restore one of them.")
	fs.StringVar(&cfg.AgeDuration, "age", "", "<value>|Maximum age to duration for the navigation history.\nSupports string values such as 5m, 8h, 3d, 1w.\nDefaut's to '1w'.")
	fs.StringVar(&cfg.DatabasePath, "dbpath", "", "<path>|Path to the database file to store navigation history.\nDefaut's to %USERPROFILE%\\fldrecall.db")
	fs.IntVar(&cfg.Interval, "interval", InvalidInterval, "<value>|Interval time in seconds between snapshots.")
	fs.BoolVar(&cfg.NoHeader, "no-header", false, "|Do not show product header when running a command.")
	fs.BoolVar(&cfg.Tui, "tui", false, "|Use a text user interface for commands that support it such as --recall.")
	fs.BoolVar(&cfg.Verbose, "verbose", false, "|Enable verbose output for the command.")
	fs.BoolVar(&cfg.Version, "version", false, "|Show the product version.")

	// The flag library automatically registers `--help`, `-help` and `-h` flags.
	// We register the help flag specifically to make sure this flag is printed in our custom fs.Usage() function.
	fs.BoolVar(&cfg.Help, "help", false, "|Show this usage message.")

	// Attach the custom usage printer
	fs.Usage = func() {
		// This function can be called for multiple reasons:
		// 1. Parsing errors. When called, the parsing error is already printed to fs.Output().
		// 2. One of `--help`, `-help` or `-h` flags was used.
		//    Since we specifically register a manual `help` flag in our flagset, the flag library will not
		//    call this function for `--help` and `-help` but it does for `-h`.

		// Force usage text to be displayed on stdout by temporary switching output to stdout
		originalOutput := fs.Output() // os.Stderr or os.Stdout
		fs.SetOutput(os.Stdout)

		// Show an empty line between the error and the usage text (on stdout)
		fmt.Fprintln(os.Stdout)

		// Print usage text
		printUsage(fs)

		// Restore output to whatever it was set
		fs.SetOutput(originalOutput)
	}

	return fs
}

// getOrderedFlags visits all flags in a flagset and make a slice with them.
// The returned slices is also ordered so that `version` and `help` flags are last.
func getOrderedFlags(fs *flag.FlagSet) []*flag.Flag {
	flags := make([]*flag.Flag, 0)

	// Create a slice with all flags, skipping some flags...
	fs.VisitAll(func(f *flag.Flag) {
		if f.Name == "verbose" ||
			f.Name == "version" ||
			f.Name == "help" ||
			f.Name == "no-header" {
			return // skip
		}
		flags = append(flags, f)
	})

	// Add our bottom flags at the end of the list.
	flags = append(flags, fs.Lookup("no-header"))
	flags = append(flags, fs.Lookup("verbose"))
	flags = append(flags, fs.Lookup("version"))
	flags = append(flags, fs.Lookup("help"))

	return flags
}

// StringSplitAtLast splits a given string at the last occurance of the given separator.
func StringSplitAtLast(s, separator string) []string {
	// Find the last occurrence of the separator
	i := strings.LastIndex(s, separator)

	// If the separator is not found, return the original string as a single-element slice
	if i == -1 {
		return []string{s}
	}

	// Slice the string before and after the last separator
	return []string{
		s[:i],
		s[i+len(separator):],
	}
}

// printUsage print a usage string that output each arguments and then examples.
func printUsage(fs *flag.FlagSet) {
	output := fs.Output() // os.Stderr

	// Print static usage header
	const usageText = `Usage:
    fldrecall --install [--autostart]
    fldrecall --uninstall
    fldrecall --print [--no-header]
    fldrecall --cleanup --age 3d [--no-header] [--verbose]
    fldrecall --export <path> [--no-header] [--verbose]
    fldrecall --monitor [--no-header] --dbpath <path>
    fldrecall --recall [--tui] [--no-header]
    fldrecall --version [--verbose]
    fldrecall --help
	`
	fmt.Fprintln(output, usageText)

	// Print all flags and their descriptions in a 2 columns layout.
	// Column 0 is the name of the argument and its value descriptor such as `<path>`.
	// Column 1 is the flag's usage description. The description can contain \n character to force the following text to be displayed on the next line.
	// For example:
	// |----------------------------|---------------------------------------------------|
	// `  --dbpath <path>            Path to the database file to store the             `
	// `                             navigation history.                                `

	fmt.Fprintln(output, "Flags:")

	orderedFlags := getOrderedFlags(fs)
	for _, f := range orderedFlags {
		// Split our custom usage metadata format: `<placeholder>|Description string`.
		// Using StringSplitAtLast() instead of strings.SplitN(f.Usage, "|", 2) to support
		// placeholders that contains optional names.
		// For example `<path|uuid>`.
		parts := StringSplitAtLast(f.Usage, "|")

		placeholder := ""
		description := f.Usage

		if len(parts) == 2 {
			placeholder = parts[0]
			description = parts[1]
		}

		// Construct flag component (for example "--install <path>")
		flagStr := "  --" + f.Name
		if placeholder != "" {
			flagStr += " " + placeholder
		}

		// Split the description into multiple lines to handle clean indentation alignment
		lines := strings.Split(description, "\n")

		// Target column where the 2nd column (description text) must begin
		const targetCol = 30

		// Print the first line
		if len(flagStr) < targetCol {
			// Pad the remaining space up to column targetCol
			padding := strings.Repeat(" ", targetCol-len(flagStr))
			fmt.Fprintf(output, "%s%s%s\n", flagStr, padding, lines[0])
		} else {
			// If the flag declaration is too long that it breaks our alignement...

			// Print it on its own line
			fmt.Fprintln(output, flagStr)

			// Then align the description
			padding := strings.Repeat(" ", targetCol)
			fmt.Fprintf(output, "%s%s\n", padding, lines[0])
		}

		// Print any multi-line description wrap-arounds exactly at column targetCol
		for i := 1; i < len(lines); i++ {
			padding := strings.Repeat(" ", targetCol)
			fmt.Fprintf(output, "%s%s\n", padding, lines[i])
		}
	}
	fmt.Fprintln(output)

	// Print static examples
	const exampleText = `Examples:
	fldrecall --export %%USERPROFILE%%\fldrecall.json --dbpath %%USERPROFILE%%\fldrecall.db
	fldrecall --print
	fldrecall --monitor --dbpath %%USERPROFILE%%\fldrecall.db --interval 300
	`

	fmt.Fprintf(output, exampleText) //Bug: can not use fmt.Fprintln() without error: "fmt.Fprintln call has possible Printf formatting directive %U"
}

// isDatabaseConnectionRequired checks if a database connection is required for executing the requested command
func isDatabaseConnectionRequired(cfg Config) bool {
	switch {
	case cfg.CommandInstall:
		return false
	case cfg.CommandUninstall:
		return false
	case cfg.CommandPrint:
		return false
	default:
		return true
	}
}

// isDatabaseMustExists checks if a database file must already exists for executing the requested command
func isDatabaseMustExists(cfg Config) bool {
	switch {
	case cfg.CommandCleanup:
		return true
	case cfg.CommandExport != "":
		return true
	case cfg.CommandRecall:
		return true
	default:
		return false
	}
}

func run(args []string) ExitCode {
	var cfg Config
	fs := newAppFlagSet(&cfg)

	// Manually parse for `--no-header` and `--version` arguments before calling fs.Parse().
	// In case of parsing errors, the error will be printed before the flag library will call our custom fs.Usage().
	// So we must print the application's header or version before doing the actual parsing.
	cfg.NoHeader = hasArgument("no-header")
	cfg.Verbose = hasArgument("verbose")
	cfg.Version = hasArgument("version")

	// Should we only print the version ?
	if cfg.Version {
		printVersion(cfg.Verbose)
		return ExitCodeSuccess
	}

	// Print application header, unless specified not to
	if !cfg.NoHeader {
		printHeader()
		printVersion(false)
	}

	var err error

	// Parse arguments
	fs.SetOutput(os.Stderr) // parsing errors should be printed to stderr
	err = fs.Parse(args)
	fs.SetOutput(os.Stdout) // after parsing, following outputs should be printed to stdout
	if err != nil {

		// The flag library automatically registers `--help`, `-help` and `-h` flags.
		// When specified on the command line, these flags reports the specific error `flag.ErrHelp` on parsing.
		// Since we specifically register a manual `help` flag in our flagset, the flag library do not report
		// the error `flag.ErrHelp` for `--help` and `-help` but it does for `-h`.
		if err == flag.ErrHelp {
			// There is no need to call printUsage(fs) since the flag library has already called fs.Usage() because of the error.
			return ExitCodeSuccess
		}

		reportArgumentParsingError("invalid arguments: %v", err)
		return ExitCodeInvalidArguments
	}

	// Help flag set
	if cfg.Help {
		// Triggered by `--help`, `-help`
		printUsage(fs)
		return ExitCodeSuccess
	}

	// Check optional argument, set default value if unspecified
	if cfg.Interval == InvalidInterval {
		cfg.Interval = DefaultInterval
	}
	if cfg.DatabasePath == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			reportArgumentParsingError("failed to get user's home directory: %v", err)
			return ExitCodeDatabaseOpenFailed
		}
		cfg.DatabasePath = filepath.Join(home, "fldrecall.db")
	}
	if cfg.AgeDuration == "" {
		cfg.AgeDuration = "1w"
	}

	// Count how many commands are specified in the arguments
	// Do not count `--version` and `--help` as these were already processed above.
	commandsSet := 0
	for _, set := range []bool{cfg.CommandCleanup, cfg.CommandExport != "", cfg.CommandInstall, cfg.CommandUninstall, cfg.CommandPrint, cfg.CommandMonitor, cfg.CommandRecall} {
		if set {
			commandsSet++
		}
	}

	// Act accordingly if too none or too many are specified
	switch {
	case commandsSet == 0:
		// No command specified. Do not know that to do.
		fmt.Fprint(os.Stderr, "no command specified\n\n")

		// Then show help message.
		printUsage(fs)
		return ExitCodeInvalidCommand
	case commandsSet > 1:
		reportArgumentParsingError("please specify only one command at a time")
		return ExitCodeInvalidCommand
	}

	// Check options that are only valid with a specific command
	if cfg.AutoStart && !cfg.CommandInstall {
		reportArgumentParsingError("--autostart can only be used with --install")
		return ExitCodeInvalidArguments
	}

	// Check if a pre-existing database is required for the command
	if isDatabaseMustExists(cfg) {
		// Delete the database if it alreadu exists
		if !utils.FileExists(cfg.DatabasePath) {
			reportArgumentParsingError("failed to find the existing database: %s", cfg.DatabasePath)
			return ExitCodeFileNotFound
		}
	}

	//Lock this goroutine to the current OS thread so that COM initializations (which are thread-bound) do not change.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	// Initialize COM library
	ole.CoInitialize(0)
	defer ole.CoUninitialize()

	// Define a database object.
	// That is cleaned up only when non-null.
	// The database connection object will be set when a connection is required
	var dbConn *sql.DB
	defer func() {
		if dbConn != nil {
			dbConn.Close()
		}
	}()

	if isDatabaseConnectionRequired(cfg) {
		// If database is specified, try to connect to it.
		dbConn, err = sql.Open("sqlite", cfg.DatabasePath)
		if err != nil {
			reportArgumentParsingError("failed to connect to database '%s' with error: %v", cfg.DatabasePath, err)
			return ExitCodeDatabaseOpenFailed
		}

		// Do we need to create the tables ?
		exists, err := recall.AllTablesExists(dbConn)
		if err != nil {
			reportArgumentParsingError("failed to detect existing tables in database '%s' with error: %v", cfg.DatabasePath, err)
			return ExitCodeDatabaseExistingTablesCheckFailed
		}
		if !exists {
			// They do not exists, create them
			fmt.Printf("Creating tables in database...\n")
			err = recall.CreateTables(dbConn)
			if err != nil {
				reportArgumentParsingError("failed to create tables in database '%s' with error: %v", cfg.DatabasePath, err)
				return ExitCodeDatabaseTablesCreateFailed
			}
		} else {
			// Existing tables in this database

			// Print latest snapshot
			latestId, err := recall.GetLatestSnapshotId(dbConn)
			if err == nil && latestId != recall.InvalidId {
				snapshot, err := recall.LoadSnapshot(dbConn, latestId)
				if err == nil {
					fmt.Printf("Latest snapshot is %s\n", snapshot.String())
				}
			}

			// Print database size
			count, err := recall.GetSnapshotsCount(dbConn)
			if err == nil {
				fmt.Printf("Snapshots in database: %d\n", count)
			}
		}
	}

	// Show specific argument values based on the command
	if cfg.Verbose {
		fmt.Fprintf(os.Stdout, "Using verbose output.\n")
	}
	fmt.Fprintf(os.Stdout, "Using database at %s.\n", cfg.DatabasePath)
	switch {
	case cfg.CommandCleanup:
		fmt.Fprintf(os.Stdout, "Cleaning all snapshots older than %s.\n", cfg.AgeDuration)
	case cfg.CommandMonitor:
		if cfg.Interval > 60 {
			fmt.Fprintf(os.Stdout, "Saving snapshots every %d seconds (%s).\n", cfg.Interval, age.FormatSeconds(cfg.Interval))
		} else {
			fmt.Fprintf(os.Stdout, "Saving snapshots every %d seconds.\n", cfg.Interval)
		}
	}

	// Call the actual command helpers
	switch {
	case cfg.CommandCleanup:
		err = cmdCleanup(dbConn, cfg)
	case cfg.CommandExport != "":
		err = cmdExport(dbConn, cfg)
	case cfg.CommandInstall:
		err = cmdInstall(cfg)
	case cfg.CommandUninstall:
		err = cmdUninstall(cfg)
	case cfg.CommandPrint:
		err = cmdPrint(cfg)
	case cfg.CommandMonitor:
		err = cmdMonitor(dbConn, cfg)
	case cfg.CommandRecall:
		err = cmdRecall(dbConn, cfg)
	}

	// Check for an error while running a command.
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return ExitCodeCommandFailed
	}
	return ExitCodeSuccess
}

// cmdCleanup Cleanup the database nagivation history older than a duration string.
func cmdCleanup(db *sql.DB, cfg Config) error {
	duration, err := age.ParseDurationString(cfg.AgeDuration)
	if err != nil {
		return err
	}

	// Capture how many snapshots before the operation
	before := 0
	if cfg.Verbose {
		before, err = recall.GetSnapshotsCount(db)
		if err != nil {
			return err
		}
	}

	startTime := time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC)
	endTime := duration.GetCutoffTime()

	// Show confirmation
	fmt.Printf("\nYou want to delete snapshots older than %s.", endTime.Round(time.Second).String())

	if cfg.Verbose {
		count, err := recall.CountSnapshotsInInterval(db, startTime, endTime)
		if err != nil {
			return err
		}
		fmt.Printf("\nIf you proceed, you will delete %d snapshots.", count)
	}

	fmt.Printf("\nAre you sure (y/n) ? ")

	var input string
	_, err = fmt.Scanln(&input)
	if err != nil {
		return err
	}

	yes, err := ParseYesNo(input)
	if err != nil {
		return err
	}

	// If user has answered 'no', abort the operation
	if !yes {
		return nil
	}

	// Proceed
	err = recall.DeleteSnapshotsInInterval(db, startTime, endTime)
	if err != nil {
		return err
	}

	// Capture how many snapshots after the operation
	after := 0
	if cfg.Verbose {
		after, err = recall.GetSnapshotsCount(db)
		if err != nil {
			return err
		}

		// Print a confirmation message
		if after <= before {
			diff := before - after
			fmt.Printf("Deleted %d snapshots.\n", diff)
		}
	}

	return nil
}

// cmdMonitor monitors the navigation history at the given interval and store it in the database.
func cmdMonitor(db *sql.DB, cfg Config) error {
	type State string

	const (
		StateWaiting    State = "WAITING"
		StateProcessing State = "PROCESSING"
		StateDone       State = "DONE"
	)

	// Create a context that listens for Ctrl+C (os.Interrupt)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop() // Clean up resources when main exits

	// Loop indefinitely until we press CTRL+C
	state := StateWaiting
	for state != StateDone {
		switch state {
		case StateWaiting:
			spin := spinner.New("Waiting for next snapshot ")

			// Define when the wait should end and run the animatio
			endWait := time.Now().Add(time.Duration(cfg.Interval) * time.Second)
			spin.AnimateUntilWithContext(ctx, 80*time.Millisecond, endWait)

			// Did we triggered the context ?
			if ctx.Err() != nil {
				fmt.Printf("Interrupted!\n")

				// Next state
				state = StateDone
				break
			}

			// Next state
			state = StateProcessing
		case StateProcessing:
			fmt.Printf("Snapshot: ")

			// Take & save a snapshot
			snapshot, err := recall.CreateSnapshotNow()
			if err != nil {
				return err
			}
			err = recall.SaveSnapshot(db, &snapshot)
			if err != nil {
				return err
			}

			// Remove " (just now)" from snapshot description.
			// Since all snapshots were taken "just now", there is no point in printing this value.
			desc := snapshot.String()
			desc = strings.ReplaceAll(desc, " (just now)", "")

			// Print snapshot description
			fmt.Printf("%s.\n", desc)

			// Next state
			state = StateWaiting
		}
	}

	err := ctx.Err()
	return err
}

// getAppShortcuts get all application shortcuts for the application.
// The first slice contains the Start Menu shortcuts (shell:programs).
// The second slice contains the shortcuts that may exist in shell:startup directory.
func getAppShortcuts() (shortcuts []shortcut.Shortcut, startup []shortcut.Shortcut, err error) {

	homeDir, err := os.UserHomeDir()
	if err != nil {
		return nil, nil, err
	}

	appDataDir, err := os.UserConfigDir()
	if err != nil {
		return nil, nil, err
	}

	winDir, err := windows.GetWindowsDirectory()
	if err != nil {
		return nil, nil, err
	}

	// Find directory `%APPDATA%\Microsoft\Windows\Start Menu\Programs`
	programsDir := filepath.Join(appDataDir, "Microsoft", "Windows", "Start Menu", "Programs")
	info, err := os.Stat(programsDir)
	if err != nil {
		return nil, nil, err
	}
	if !info.IsDir() {
		err = fmt.Errorf("path is not a directory: %s", programsDir)
		return nil, nil, err
	}

	// Find directory `%APPDATA%\Microsoft\Windows\Start Menu\Programs\Startup`
	startupDir := filepath.Join(programsDir, "Startup")
	info, err = os.Stat(startupDir)
	if err != nil {
		return nil, nil, err
	}
	if !info.IsDir() {
		err = fmt.Errorf("path is not a directory: %s", startupDir)
		return nil, nil, err
	}

	// Find the path to this executable
	exePath, err := os.Executable()
	if err != nil {
		return nil, nil, fmt.Errorf("failed to find executable path: %v", err)
	}

	iconPath := exePath + ",0"

	explorerIconWinDir := filepath.Join(winDir, "System32", "SHELL32.dll") + ",3"

	// Monitoring (5 minutes) shortcut
	{
		sc := shortcut.Shortcut{
			ShortcutPath:     filepath.Join(programsDir, monitorShortcutName), // Path where shortcut is saved
			Target:           exePath,                                         // Path to executable
			Arguments:        "--monitor --interval 300",                      // Optional arguments
			Description:      "Monitor File Explorer windows every 5 minutes",
			IconLocation:     iconPath, // Target path or .ico file
			WorkingDirectory: homeDir,
		}
		shortcuts = append(shortcuts, sc)

		// Define the same Monitor shortcut but in startup
		sc.ShortcutPath = filepath.Join(startupDir, startupShortcutName)
		startup = append(startup, sc)
	}

	// Manual restore shortcut
	{
		sc := shortcut.Shortcut{
			ShortcutPath:     filepath.Join(programsDir, "FolderRecall - Recall.lnk"), // Path where shortcut is saved
			Target:           exePath,                                                 // Path to executable
			Arguments:        "--recall --tui",                                        // Optional arguments
			Description:      "Restore a snapshot from the database",
			IconLocation:     iconPath, // Target path or .ico file
			WorkingDirectory: homeDir,
		}
		shortcuts = append(shortcuts, sc)
	}

	// Manual uninstall shortcut
	{
		sc := shortcut.Shortcut{
			ShortcutPath:     filepath.Join(programsDir, "FolderRecall - Uninstall.lnk"), // Path where shortcut is saved
			Target:           exePath,                                                    // Path to executable
			Arguments:        "--uninstall",                                              // Optional arguments
			Description:      "Uninstalls all shortcuts for this application",
			IconLocation:     iconPath, // Target path or .ico file
			WorkingDirectory: homeDir,
		}
		shortcuts = append(shortcuts, sc)
	}

	// Cleanup after 1 week shortcut
	{
		sc := shortcut.Shortcut{
			ShortcutPath:     filepath.Join(programsDir, "FolderRecall - Cleanup.lnk"), // Path where shortcut is saved
			Target:           exePath,                                                  // Path to executable
			Arguments:        "--cleanup --age 1w",                                     // Optional arguments
			Description:      "Cleanup snapshots older than 1 week",
			IconLocation:     iconPath, // Target path or .ico file
			WorkingDirectory: homeDir,
		}
		shortcuts = append(shortcuts, sc)
	}

	// Open startup folder
	{
		sc := shortcut.Shortcut{
			ShortcutPath:     filepath.Join(programsDir, "FolderRecall - Open Startup Folder.lnk"), // Path where shortcut is saved
			Target:           startupDir,                                                           // Path to executable
			Description:      "Open Startup Folder",
			IconLocation:     explorerIconWinDir, // Target path or .ico file
			WorkingDirectory: homeDir,
		}
		shortcuts = append(shortcuts, sc)
	}

	return shortcuts, startup, nil
}

// createShortcut creates the given shortcut, overwriting any existing one, and prints a confirmation.
func createShortcut(sc shortcut.Shortcut) error {
	err := shortcut.Create(sc)
	if err != nil {
		return fmt.Errorf("failed to create shortcut %s: %v", sc.ShortcutPath, err)
	}

	scFileName := filepath.Base(sc.ShortcutPath)
	scDir := filepath.Dir(sc.ShortcutPath)
	fmt.Printf("Created shortcut '%s' in directory %s.\n", scFileName, scDir)
	return nil
}

// cmdInstall installs the Start Menu shortcuts of this application.
// The shortcut in shell:startup directory is only installed when cfg.AutoStart is set.
func cmdInstall(cfg Config) error {
	programs, startup, err := getAppShortcuts()
	if err != nil {
		return err
	}

	// Print the warning first. The application may be terminated as soon as the startup shortcut is created.
	if cfg.AutoStart {
		fmt.Println("Warning: Windows Defender may quarantine this application and its shortcuts because --autostart registers the application to start with Windows.")
		fmt.Println("If this happens, see 'Protection history' in Windows Security to restore it.")
		fmt.Println()
	}

	for _, sc := range programs {
		err = createShortcut(sc)
		if err != nil {
			return err
		}
	}

	if cfg.AutoStart {
		for _, sc := range startup {
			err = createShortcut(sc)
			if err != nil {
				return err
			}
		}
		return nil
	}

	if !cfg.AutoStart {
		fmt.Println()
		fmt.Printf("Monitoring does not start automatically with Windows. To enable it manually:\n")
		fmt.Printf("  1. Press Win+R, type 'shell:programs' and press Enter.\n")
		fmt.Printf("  2. Copy the shortcut '%s'.\n", monitorShortcutName)
		fmt.Printf("  3. Press Win+R, type 'shell:startup' and press Enter.\n")
		fmt.Printf("  4. Paste the shortcut in this folder.\n")
	}

	// Success
	return nil
}

// cmdUninstall uninstalls all shortcuts for this application such as in shell:startup directory.
func cmdUninstall(cfg Config) error {
	programs, startup, err := getAppShortcuts()
	if err != nil {
		return err
	}

	for _, sc := range append(programs, startup...) {
		// Is this shortcut exists ?
		info, err := os.Stat(sc.ShortcutPath)
		if err != nil {
			// Shortcut does not exists, that's fine!
			fmt.Printf("Shortcut not found: %s.\n", sc.ShortcutPath)
			continue
		}
		if info.IsDir() {
			err = fmt.Errorf("path is not a shortcut: %s", sc.ShortcutPath)
			return err
		}

		// Delete this shortcut
		err = os.Remove(sc.ShortcutPath)
		if err != nil {
			return fmt.Errorf("failed to delete shortcut %s: %v", sc.ShortcutPath, err)
		}

		scFileName := filepath.Base(sc.ShortcutPath)
		scDir := filepath.Dir(sc.ShortcutPath)
		fmt.Printf("Deleted shortcut '%s' from directory %s.\n", scFileName, scDir)
	}

	// Success
	return nil
}

// cmdPrint get the current list of directories from File Explorer and print them on the console.
func cmdPrint(cfg Config) error {
	snapshot, err := recall.CreateSnapshotNow()
	if err != nil {
		return err
	}

	snapshot.Sort()

	fmt.Printf("\n")
	fmt.Printf("Directories at %s : \n\n", snapshot.Timestamp)
	for idx, dir := range snapshot.Directories {
		fmt.Printf("%02d: %s\n", idx, dir.Path)
	}

	return nil
}

// cmdExport exports the current history to a json file.
func cmdExport(db *sql.DB, cfg Config) error {
	fmt.Printf("\n")
	fmt.Printf("Exporting snapshots.\n")
	fmt.Printf("  Database: %s\n", cfg.DatabasePath)
	fmt.Printf("  File:     %s\n", cfg.CommandExport)

	count, err := recall.ExportSnapshotsToJson(db, cfg.CommandExport)
	if err != nil {
		return err
	}

	if cfg.Verbose {

		fmt.Printf("\nExported %d snapshots.\n", count)
	}

	return nil
}

// ParseYesNo parses a string into a yes or no answer
func ParseYesNo(str string) (bool, error) {
	if str == "y" ||
		str == "Y" ||
		str == "yes" ||
		str == "YES" ||
		str == "1" {
		return true, nil
	}

	if str == "n" ||
		str == "N" ||
		str == "no" ||
		str == "NO" ||
		str == "0" {
		return false, nil
	}

	err := fmt.Errorf("unknown yes/no value: %s", str)
	return false, err
}

// cmdRecall shows the latest snapshots and ask to restore one of them.
// When the `--tui` option is set, the snapshot is picked using a text user interface.
// Otherwise, the snapshots are printed on the console and the user enters the index of the desired snapshot.
func cmdRecall(db *sql.DB, cfg Config) error {
	candidates, err := recall.GetSnapshotRecallCandidates(db)
	if err != nil {
		return err
	}

	if candidates.Count() == 0 {
		fmt.Printf("No candidates for recall operation.\n")
		return nil
	}

	var snapshot *recall.Snapshot
	if cfg.Tui {
		snapshot, err = pickRecallSnapshotTui(candidates)
	} else {
		snapshot, err = pickRecallSnapshotLegacy(candidates)
	}
	if err != nil {
		return err
	}
	if snapshot == nil {
		fmt.Printf("Recall cancelled.\n")
		return nil
	}

	return confirmAndRestoreSnapshot(snapshot)
}

// pickRecallSnapshotLegacy prints the given candidates on the console and asks the user to enter the index of the snapshot to recall.
func pickRecallSnapshotLegacy(candidates *recall.Candidates) (*recall.Snapshot, error) {
	absoluteIndex := 0

	fmt.Printf("Daily snapshots:\n")
	for _, snapshot := range candidates.Daily {
		fmt.Printf("%2d: %s\n", absoluteIndex, snapshot.String())
		absoluteIndex += 1
	}
	fmt.Printf("\n")

	fmt.Printf("Hourly snapshots:\n")
	for _, snapshot := range candidates.Hourly {
		fmt.Printf("%2d: %s\n", absoluteIndex, snapshot.String())
		absoluteIndex += 1
	}
	fmt.Printf("\n")

	fmt.Printf("Latest snapshots:\n")
	for _, snapshot := range candidates.Latest {
		fmt.Printf("%2d: %s\n", absoluteIndex, snapshot.String())
		absoluteIndex += 1
	}
	fmt.Printf("\n")

	fmt.Printf("Enter your desired snapshot to recall: ")

	// Scanln reads user input until a newline (\n) or space is hit
	var input string
	_, err := fmt.Scanln(&input)
	if err != nil {
		return nil, err
	}

	// Convert to integer
	absoluteIndex, err = strconv.Atoi(input)
	if err != nil {
		return nil, err
	}
	if absoluteIndex >= candidates.Count() {
		err = fmt.Errorf("failed to recall snapshot: index out of scope")
		return nil, err
	}

	// Get the snapshot to restore
	snapshot := candidates.GetSnapshotByAbsIndex(absoluteIndex)
	if snapshot == nil {
		err = fmt.Errorf("failed to recall snapshot: snapshot is nil")
		return nil, err
	}

	return snapshot, nil
}

// pickRecallSnapshotTui shows a text user interface for picking a snapshot to recall within the given candidates.
// Returns nil if the user cancelled.
func pickRecallSnapshotTui(candidates *recall.Candidates) (*recall.Snapshot, error) {
	// Build a single list of snapshots with the latest snapshot at the end.
	snapshots := make([]*recall.Snapshot, 0, candidates.Count())

	// The categories overlap: the same database snapshot can be both a Daily, an Hourly and a Latest candidate.
	// Detect duplicates by Id using a map
	seen := make(map[int]bool, candidates.Count())

	// Browse each category which have an independent copy of the snapshot.
	categories := [][]*recall.Snapshot{candidates.Daily, candidates.Hourly, candidates.Latest}
	for _, category := range categories {

		// for each category, skip the snapshot if it is already "seen" (using the Id)
		for _, snapshot := range category {
			if seen[snapshot.Id] {
				continue
			}

			// This is a new snapshot
			seen[snapshot.Id] = true
			snapshots = append(snapshots, snapshot)
		}
	}

	// Since we browsed each category individually, the unique list of snapshots is not ordered.
	// Sort from oldest to newest.
	recall.SortSnapshots(snapshots)

	return runSnapshotPicker(snapshots)
}

// confirmAndRestoreSnapshot asks the user to confirm the recall of the given snapshot and restores it.
func confirmAndRestoreSnapshot(snapshot *recall.Snapshot) error {
	fmt.Printf("\nYou want to recall the following snapshot:\n")
	fmt.Printf("%s\n", snapshot.String())
	fmt.Printf("\nAre you sure (y/n) ? ")

	var input string
	_, err := fmt.Scanln(&input)
	if err != nil {
		return err
	}

	yes, err := ParseYesNo(input)
	if err != nil {
		return err
	}

	// If user has answered 'no', abort the operation
	if !yes {
		return nil
	}

	// Proceed
	err = snapshot.Restore()
	if err != nil {
		return fmt.Errorf("unable to restore snapshot: %v", err)
	}

	return nil
}
