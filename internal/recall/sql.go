package recall

import (
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"

	_ "modernc.org/sqlite" // Pure Go SQLite driver
)

//go:embed schema.sql
var databaseSchema string

// CreateTables initializes the schema for the program.
func CreateTables(db *sql.DB) error {
	_, err := db.Exec("PRAGMA foreign_keys = ON;")
	if err != nil {
		return err
	}

	// Get all Create() statements as a string slice
	queries := []string{
		// Snapshots Table
		`CREATE TABLE IF NOT EXISTS snapshots (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			timestamp DATETIME NOT NULL
		);`,

		// Unique Directories Table
		`CREATE TABLE IF NOT EXISTS directories (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			path TEXT NOT NULL UNIQUE
		);`,

		// Many-to-Many Junction Table
		`CREATE TABLE IF NOT EXISTS snapshot_directories (
			snapshot_id INTEGER NOT NULL,
			directory_id INTEGER NOT NULL,
			PRIMARY KEY (snapshot_id, directory_id),
			FOREIGN KEY (snapshot_id) REFERENCES snapshots(id) ON DELETE CASCADE,
			FOREIGN KEY (directory_id) REFERENCES directories(id) ON DELETE CASCADE
		);`,
	}

	for _, query := range queries {
		_, err := db.Exec(query)
		if err != nil {
			return err
		}
	}

	return nil
}

// FindDirectoryId searches the database and returns the ID of a directory that matches the given path.
// Returns -1 and nil error if the directory does not exist.
func FindDirectoryId(db *sql.DB, path string) (int, error) {
	var id int
	query := `SELECT id FROM directories WHERE path = ?`
	err := db.QueryRow(query, path).Scan(&id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return -1, nil // Not found
		}
		return -1, err // Real database error
	}
	return id, nil
}

// SaveSnapshot saves a complete Snapshot struct (including its Directories) to the database.
// Existing entries (snapshot or directories) are resolves and new entries are inserted into the database.
func SaveSnapshot(db *sql.DB, snapshot *Snapshot) error {
	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("failed to begin tx: %w", err)
	}
	defer tx.Rollback()

	// Create a copy of the snapshot which may get modified with new ids
	copy := *snapshot

	// Resolve or insert the Snapshot ID
	if copy.Id == -1 {
		result, err := tx.Exec(`INSERT INTO snapshots (timestamp) VALUES (?)`, copy.Timestamp)
		if err != nil {
			return fmt.Errorf("failed to insert snapshot: %w", err)
		}
		snapID, err := result.LastInsertId()
		if err != nil {
			return fmt.Errorf("failed to get snapshot id: %w", err)
		}
		copy.Id = int(snapID)
	}

	// Prepare statements inside transaction for speed
	insertDirStmt, err := tx.Prepare(`INSERT INTO directories (path) VALUES (?)`)
	if err != nil {
		return err
	}
	defer insertDirStmt.Close()

	// Loop through directories and resolve ids
	for i, dir := range copy.Directories {
		// If ID is -1, check the DB to know if we must insert or query
		if dir.Id == -1 {

			// Query via transaction space to see context of current block
			existingId, err := FindDirectoryId(db, dir.Path)
			if existingId == -1 {
				// Truly new path; insert it into the DB
				res, err := insertDirStmt.Exec(dir.Path)
				if err != nil {
					return fmt.Errorf("failed to insert new path %s: %w", dir.Path, err)
				}
				newId, err := res.LastInsertId()
				if err != nil {
					return err
				}
				copy.Directories[i].Id = int(newId)
			} else if err != nil {
				// An actual error occured, abort
				return err
			} else {
				// Found an existing path; reuse its ID
				copy.Directories[i].Id = existingId
			}
		}
	}

	// Prepare statements inside transaction for speed
	bridgeStmt, err := tx.Prepare(`INSERT OR IGNORE INTO snapshot_directories (snapshot_id, directory_id) VALUES (?, ?)`)
	if err != nil {
		return err
	}
	defer bridgeStmt.Close()

	// Loop through directory ids and link them with a snapshot id
	for _, dir := range copy.Directories {
		_, err = bridgeStmt.Exec(copy.Id, dir.Id)
		if err != nil {
			return fmt.Errorf("failed to link snapshot to directory: %w", err)
		}
	}

	// Commit the transaction
	err = tx.Commit()
	if err != nil {
		return fmt.Errorf("failed to commit the transaction: %w", err)
	}

	// Update the given snapshot
	*snapshot = copy

	return nil
}

// InsertSnapshots inserts multiple Snapshots in the database
func InsertSnapshots(db *sql.DB, snapshots []*Snapshot) error {
	for _, snapshot := range snapshots {
		err := SaveSnapshot(db, snapshot)
		if err != nil {
			return err
		}
	}
	return nil
}

// FindSnapshotId searches for a snapshot by its exact timestamp.
// Returns -1 and nil error if no snapshot matches the timestamp.
func FindSnapshotId(db *sql.DB, timestampd time.Time) (int, error) {
	var id int
	query := `SELECT id FROM snapshots WHERE timestamp = ?`
	err := db.QueryRow(query, timestampd).Scan(&id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return -1, nil
		}
		return -1, err
	}
	return id, nil
}

// LoadSnapshot loads a complete Snapshot struct (including its Directories) using its ID.
func LoadSnapshot(db *sql.DB, id int) (*Snapshot, error) {
	// Fetch the main snapshot metadata
	var snapshot Snapshot
	querySnap := `SELECT id, timestamp FROM snapshots WHERE id = ?`
	err := db.QueryRow(querySnap, id).Scan(&snapshot.Id, &snapshot.Timestamp)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("snapshot with id %d not found: %w)", id, err)
		}
		return nil, err
	}

	// Fetch all directories associated with this snapshot via the junction table
	queryDirs := `
		SELECT d.id, d.path 
		FROM directories d
		JOIN snapshot_directories ON d.id = snapshot_directories.directory_id
		WHERE snapshot_directories.snapshot_id = ?`

	rows, err := db.Query(queryDirs, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var dir Directory
		err := rows.Scan(&dir.Id, &dir.Path)
		if err != nil {
			return nil, err
		}
		snapshot.Directories = append(snapshot.Directories, dir)
	}

	err = rows.Err()
	if err != nil {
		return nil, err
	}

	return &snapshot, nil
}

// GetLatestSnapshotId finds the Id of the most recent snapshot in the database.
func GetLatestSnapshotId(db *sql.DB) (int, error) {
	latestId := InvalidId

	// Order by timestamp descending and limit to 1 to find the newest entry
	query := `SELECT id FROM snapshots ORDER BY timestamp DESC LIMIT 1`
	err := db.QueryRow(query).Scan(&latestId)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return InvalidId, fmt.Errorf("no snapshots found in database")
		}
		return InvalidId, err
	}

	return latestId, nil
}

// GetLatestSnapshot finds the most recent snapshot in the database and loads it completely.
func GetLatestSnapshot(db *sql.DB) (*Snapshot, error) {
	latestId, err := GetLatestSnapshotId(db)
	if err != nil {
		return nil, err
	}

	snapshot, err := LoadSnapshot(db, latestId)
	return snapshot, err
}

// GetLastNSnapshotIds finds the Ids of the most recent snapshots in the database, limitting results to a maximum of `max` results.
func GetLastNSnapshotIds(db *sql.DB, max int) ([]int, error) {
	latestIds := []int{}

	// Order by timestamp descending and limit to 1 to find the newest entry
	query := `SELECT id FROM snapshots ORDER BY timestamp DESC LIMIT ?`
	rows, err := db.Query(query, max)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var id int
		err := rows.Scan(&id)
		if err != nil {
			return nil, err
		}

		latestIds = append(latestIds, id)
	}

	err = rows.Err()
	if err != nil {
		return nil, err
	}

	return latestIds, nil
}

// GetLastNSnapshots finds the most recent snapshots in the database, limitting results to a maximum of `max` results.
func GetLastNSnapshots(db *sql.DB, max int) ([]*Snapshot, error) {
	latestIds, err := GetLastNSnapshotIds(db, max)
	if err != nil {
		return nil, err
	}

	snapshots := []*Snapshot{}

	for _, id := range latestIds {
		snapshot, err := LoadSnapshot(db, id)
		if err != nil {
			return nil, err
		}

		snapshots = append(snapshots, snapshot)
	}

	return snapshots, nil
}

// GetSnapshotIdsInInterval finds the Ids of the snapshots in the database that are between the given timestamps.
func GetSnapshotIdsInInterval(db *sql.DB, start time.Time, end time.Time) ([]int, error) {
	matchingIds := []int{}

	// Order by timestamp descending and limit to 1 to find the newest entry
	query := `SELECT id FROM snapshots WHERE timestamp BETWEEN ? AND ?`
	rows, err := db.Query(query, start, end)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var id int
		err := rows.Scan(&id)
		if err != nil {
			return nil, err
		}

		matchingIds = append(matchingIds, id)
	}

	err = rows.Err()
	if err != nil {
		return nil, err
	}

	return matchingIds, nil
}

// GetSnapshotsInInterval finds the snapshots in the database that are between the given timestamps.
func GetSnapshotsInInterval(db *sql.DB, start time.Time, end time.Time) ([]*Snapshot, error) {
	matchingIds, err := GetSnapshotIdsInInterval(db, start, end)
	if err != nil {
		return nil, err
	}

	snapshots := []*Snapshot{}

	for _, id := range matchingIds {
		snapshot, err := LoadSnapshot(db, id)
		if err != nil {
			return nil, err
		}

		snapshots = append(snapshots, snapshot)
	}

	return snapshots, nil
}

// GetFirstSnapshotIdInInterval finds the Ids of the snapshots in the database that are between the given timestamps and return the first result.
func GetFirstSnapshotIdInInterval(db *sql.DB, start time.Time, end time.Time) (int, error) {
	matchingId := InvalidId

	// Make sure start < end times
	if end.Before(start) {
		tmp := start
		start = end
		end = tmp
	}

	// Order by timestamp descending and limit to 1 to find the newest entry
	query := `SELECT id FROM snapshots WHERE timestamp >= ? AND timestamp < ? ORDER BY timestamp ASC LIMIT 1`
	rows, err := db.Query(query, start, end)
	if err != nil {
		return InvalidId, err
	}
	defer rows.Close()

	for rows.Next() {
		var id int
		err := rows.Scan(&id)
		if err != nil {
			return InvalidId, err
		}

		matchingId = id
	}

	err = rows.Err()
	if err != nil {
		return InvalidId, err
	}

	return matchingId, nil
}

// GetFirstSnapshotsInInterval finds the snapshots in the database that are between the given timestamps and return the first result.
func GetFirstSnapshotsInInterval(db *sql.DB, start time.Time, end time.Time) (*Snapshot, error) {
	id, err := GetFirstSnapshotIdInInterval(db, start, end)
	if err != nil {
		return nil, err
	}

	snapshot, err := LoadSnapshot(db, id)
	if err != nil {
		return nil, err
	}

	return snapshot, nil
}

// GetSnapshotsCount queries the database and returns the total number of snapshots.
func GetSnapshotsCount(db *sql.DB) (int, error) {
	var count int

	// Using a regular COUNT query since id is the Primary Key
	query := `SELECT COUNT(id) as count FROM snapshots`

	// QueryRow is ideal here because we only expect a single row with a single column
	err := db.QueryRow(query).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("failed to count snapshots: %w", err)
	}

	return count, nil
}

// GetSnapshotRecallCandidates finds the snapshots in the database that are good recall candidates.
func GetSnapshotRecallCandidates(db *sql.DB) (*Candidates, error) {

	candidates := &Candidates{
		Daily:  []*Snapshot{},
		Hourly: []*Snapshot{},
		Latest: []*Snapshot{},
	}

	now := time.Now().Round(0)

	// append the first snapshots of the last 5 days
	for i := 5; i >= 1; i-- {
		starTime := now.AddDate(0, 0, -i)
		endTime := starTime.AddDate(0, 0, 1)

		id, err := GetFirstSnapshotIdInInterval(db, starTime, endTime)
		if err != nil {
			return nil, err
		}

		// If there is no result
		if id == InvalidId {
			continue
		}

		snapshot, err := LoadSnapshot(db, id)
		if err != nil {
			return nil, err
		}

		candidates.Daily = append(candidates.Daily, snapshot)
	}

	// append the first snapshots of the last 24 hours
	for i := 24; i >= 1; i-- {
		starTime := now.Add(time.Duration(-i) * time.Hour)
		endTime := starTime.Add(1 * time.Hour)

		id, err := GetFirstSnapshotIdInInterval(db, starTime, endTime)
		if err != nil {
			return nil, err
		}

		// If there is no result
		if id == InvalidId {
			continue
		}

		snapshot, err := LoadSnapshot(db, id)
		if err != nil {
			return nil, err
		}

		candidates.Hourly = append(candidates.Hourly, snapshot)
	}

	// append the lastest 10 snapshots
	latest, err := GetLastNSnapshotIds(db, 10)
	if err != nil {
		return nil, err
	}
	for _, id := range latest {
		// If there is no result
		if id == InvalidId {
			continue
		}

		snapshot, err := LoadSnapshot(db, id)
		if err != nil {
			return nil, err
		}

		candidates.Latest = append(candidates.Latest, snapshot)
	}

	// Simplify each categories
	candidates.Daily = SimplifySnapshotsByDirectory(candidates.Daily)
	candidates.Hourly = SimplifySnapshotsByDirectory(candidates.Hourly)
	candidates.Latest = SimplifySnapshotsByDirectory(candidates.Latest)

	return candidates, nil
}

// DeleteSnapshotById removes a single snapshot. Foreign key cascading handles child directories.
func DeleteSnapshotById(db *sql.DB, id int) error {
	_, err := db.Exec(`DELETE FROM snapshots WHERE id = ?`, id)
	return err
}

// DeleteSnapshotsOlderThanDays removes snapshots older than N days.
func DeleteSnapshotsOlderThanDays(db *sql.DB, days int) error {
	// SQLite supports standard modifiers like '-N days'
	query := `DELETE FROM snapshots WHERE timestamp < datetime('now', ?)`
	modifier := "-" + strconv.Itoa(days) + " days" // e.g., "-30 days"

	_, err := db.Exec(query, modifier)
	return err
}

// DeleteSnapshotsInInterval removes all snapshots falling within the time window.
func DeleteSnapshotsInInterval(db *sql.DB, start, end time.Time) error {
	_, err := db.Exec(`DELETE FROM snapshots WHERE timestamp BETWEEN ? AND ?`, start, end)
	return err
}

// CountSnapshotsInInterval counts how many snapshots matches the time window.
func CountSnapshotsInInterval(db *sql.DB, start time.Time, end time.Time) (int, error) {
	var count int

	// Using a regular COUNT query since id is the Primary Key
	query := `SELECT COUNT(id) as count FROM snapshots WHERE timestamp BETWEEN ? AND ?`

	// QueryRow is ideal here because we only expect a single row with a single column
	err := db.QueryRow(query, start, end).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("failed to count snapshots in interval: %w", err)
	}

	return count, nil
}

// ExportSnapshotsToJson queries all snapshots from the database and export them to a json file.
// Returns how many snapshots were exported or and error.
func ExportSnapshotsToJson(db *sql.DB, filePath string) (int, error) {
	query := `
		SELECT
			s.id, s.timestamp,
			d.id, d.path
		FROM snapshots s
		LEFT JOIN snapshot_directories sd ON s.id = sd.snapshot_id
		LEFT JOIN directories d ON sd.directory_id = d.id
		ORDER BY s.id ASC;
		`
	rows, err := db.Query(query)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	snapshotMap := make(map[int]*Snapshot)
	var snapshotOrder []int

	for rows.Next() {
		var snapshotId int
		var timestamp time.Time
		var dirId sql.NullInt64    // using sql.Null* to support potential NULL values
		var dirPath sql.NullString // using sql.Null* to support potential NULL values
		err := rows.Scan(&snapshotId, &timestamp, &dirId, &dirPath)
		if err != nil {
			return 0, err
		}

		// If snapshot is encountered for the first time, initialize it
		snapshot, exists := snapshotMap[snapshotId]
		if !exists {
			// Create a new one
			snapshot = &Snapshot{
				Id:          snapshotId,
				Timestamp:   timestamp,
				Directories: []Directory{},
			}
			snapshotMap[snapshotId] = snapshot
			snapshotOrder = append(snapshotOrder, snapshotId)
		}

		// Append directory if present (handles snapshots with no directories)
		if dirId.Valid && dirPath.Valid {
			snapshot.Directories = append(snapshot.Directories, Directory{
				Id:   int(dirId.Int64),
				Path: dirPath.String,
			})
		}
	}

	err = rows.Err()
	if err != nil {
		return 0, err
	}

	// Reconstruct ordered slice of snapshots
	snapshots := make([]Snapshot, len(snapshotOrder))
	for i, id := range snapshotOrder {
		snapshots[i] = *snapshotMap[id]
	}

	// Marshal data into pretty-printed JSON
	jsonData, err := json.MarshalIndent(snapshots, "", "\t")
	if err != nil {
		return 0, err
	}

	// Write JSON output to the specified file
	err = os.WriteFile(filePath, jsonData, 0644)
	if err != nil {
		return 0, err
	}

	// Count how many were exported
	count := len(snapshots)

	return count, nil
}

func TableExists(db *sql.DB, tableName string) (bool, error) {
	var name string
	query := `SELECT name FROM sqlite_master WHERE type='table' AND name=?;`

	err := db.QueryRow(query, tableName).Scan(&name)
	if err == sql.ErrNoRows {
		return false, nil // Table explicitly does not exist
	}
	if err != nil {
		return false, err // An actual database error occurred
	}
	return true, nil
}

func AllTablesExists(db *sql.DB) (bool, error) {
	var exists bool
	var err error

	names := []string{"snapshots", "directories", "snapshot_directories"}
	for _, name := range names {

		exists, err = TableExists(db, name)
		if err != nil {
			return false, err
		}
		if !exists {
			return false, nil
		}

	}

	// all mandatory table exists
	return true, nil
}
