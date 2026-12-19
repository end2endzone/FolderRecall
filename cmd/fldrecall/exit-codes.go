package main

// ExitCode defines all the exit codes that the application can return.
// Do not change the existing values and keep the `Exit codes` section of README.md in sync.
// Note that the go runtime also exits with code 2 on an unrecovered panic.
type ExitCode int

const (
	// ExitCodeSuccess means the application completed successfully.
	ExitCodeSuccess ExitCode = 0

	// ExitCodeCommandFailed means the requested command was executed but returned an error.
	ExitCodeCommandFailed ExitCode = 1

	// ExitCodeUnexpectedError means the application encountered an unrecoverable panic error.
	ExitCodeUnexpectedError ExitCode = 2

	// ExitCodeInvalidCommand means there is no command specified or more than one command is specified.
	ExitCodeInvalidCommand ExitCode = 3

	// ExitCodeFileNotFound means the a mandatory file is not found.
	ExitCodeFileNotFound ExitCode = 4

	// ExitCodeInvalidArguments means the command line arguments are invalid.
	ExitCodeInvalidArguments ExitCode = 5

	// ExitCodeDatabaseOpenFailed means the database can not be created or opened.
	ExitCodeDatabaseOpenFailed ExitCode = 6

	// ExitCodeDatabaseExistingTablesCheckFailed means the database existing tables check failed.
	ExitCodeDatabaseExistingTablesCheckFailed ExitCode = 7

	// ExitCodeDatabaseTablesCreateFailed means the tables can not be created in the database.
	ExitCodeDatabaseTablesCreateFailed ExitCode = 8
)
