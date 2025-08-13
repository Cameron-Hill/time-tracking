// tt.go - Minimal CLI time tracker in Go
// Usage: tt <command> [args]
// Commands: start, stop, log, list, edit, alias, aliases, status, report, cancel
// Database: ~/.tt/tt.db (SQLite)

package main

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	_ "github.com/mattn/go-sqlite3"
	"github.com/spf13/cobra"
)

const dbDirName = ".tt"
const dbFileName = "tt.db"

func homedir() string {
	h, err := os.UserHomeDir()
	if err != nil {
		return "."
	}
	return h
}

func dbPath() string {
	return filepath.Join(homedir(), dbDirName, dbFileName)
}

func ensureDB() (*sql.DB, error) {
	p := dbPath()
	dir := filepath.Dir(p)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite3", p)
	if err != nil {
		return nil, err
	}
	if err := migrate(db); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func migrate(db *sql.DB) error {
	queries := []string{
		`CREATE TABLE IF NOT EXISTS aliases (
			alias TEXT PRIMARY KEY,
			name TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS entries (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			alias TEXT,
			description TEXT,
			start_ts DATETIME,
			end_ts DATETIME
		);`,
	}
	for _, q := range queries {
		if _, err := db.Exec(q); err != nil {
			return err
		}
	}
	return nil
}

func now() time.Time { return time.Now() }

func parseTimeGuess(input string) (time.Time, error) {
	// Try RFC3339
	if t, err := time.Parse(time.RFC3339, input); err == nil {
		return t, nil
	}
	// Try HH:MM today or previous day if time > now
	if strings.Count(input, ":") == 1 {
		parts := strings.Split(input, ":")
		h, _ := strconv.Atoi(parts[0])
		m, _ := strconv.Atoi(parts[1])
		today := time.Now()
		t := time.Date(today.Year(), today.Month(), today.Day(), h, m, 0, 0, today.Location())
		return t, nil
	}
	return time.Time{}, fmt.Errorf("could not parse time: %s", input)
}

func aliasResolve(db *sql.DB, a string) (string, error) {
	if a == "" {
		return "", nil
	}
	// if alias exists, return mapped name
	var name string
	err := db.QueryRow("SELECT name FROM aliases WHERE alias = ?", a).Scan(&name)
	if err == sql.ErrNoRows {
		// treat a as its own name
		return a, nil
	} else if err != nil {
		return "", err
	}
	return name, nil
}

func cmdAlias(db *sql.DB, args []string) error {
	if len(args) == 0 {
		return errors.New("usage: tt alias <short> <name> | tt alias rm <short> | tt aliases")
	}
	if args[0] == "rm" && len(args) == 2 {
		_, err := db.Exec("DELETE FROM aliases WHERE alias = ?", args[1])
		return err
	}
	if len(args) == 1 {
		return errors.New("usage: tt alias <short> <name>")
	}
	short := args[0]
	name := strings.Join(args[1:], " ")
	_, err := db.Exec("INSERT OR REPLACE INTO aliases(alias, name) VALUES(?,?)", short, name)
	return err
}

func cmdAliases(db *sql.DB) error {
	rows, err := db.Query("SELECT alias, name FROM aliases ORDER BY alias")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var a, n string
		err := rows.Scan(&a, &n)
		if err != nil {
			return err
		}
		fmt.Printf("%s -> %s\n", a, n)
	}
	return nil
}

func cmdStart(db *sql.DB, args []string) error {
	if len(args) == 0 {
		return errors.New("usage: tt start <alias> [description]")
	}
	alias := args[0]
	desc := ""
	if len(args) > 1 {
		desc = strings.Join(args[1:], " ")
	}
	name, err := aliasResolve(db, alias)
	if err != nil {
		return err
	}
	// Check if there's already an active timer
	var id int
	err = db.QueryRow("SELECT id FROM entries WHERE end_ts IS NULL ORDER BY start_ts DESC LIMIT 1").Scan(&id)
	if err != sql.ErrNoRows && err == nil {
		return errors.New("there is already a running timer; stop it first or use tt cancel to discard")
	}
	_, err = db.Exec("INSERT INTO entries(alias, description, start_ts, end_ts) VALUES(?,?,?,NULL)", name, desc, now())
	if err != nil {
		return err
	}
	fmt.Printf("Tracking \"%s\" from %s\n", name, now().Format("15:04"))
	return nil
}

func cmdStop(db *sql.DB, args []string) error {
	// optional --at time
	var at string
	if len(args) >= 2 && args[0] == "--at" {
		at = args[1]
	}
	// find active entry
	var id int
	var s string
	err := db.QueryRow("SELECT id, start_ts FROM entries WHERE end_ts IS NULL ORDER BY start_ts DESC LIMIT 1").Scan(&id, &s)
	if err == sql.ErrNoRows {
		return errors.New("no active timer")
	} else if err != nil {
		return err
	}
	end := now()
	if at != "" {
		if t, err := parseTimeGuess(at); err == nil {
			end = t
		} else {
			return err
		}
	}
	_, err = db.Exec("UPDATE entries SET end_ts = ? WHERE id = ?", end, id)
	if err != nil {
		return err
	}
	// compute duration
	start, _ := time.Parse(time.RFC3339Nano, s)
	dur := end.Sub(start)
	fmt.Printf("Stopped entry %d at %s (%s)\n", id, end.Format("15:04"), dur.Round(time.Minute))
	return nil
}

func cmdCancel(db *sql.DB, args []string) error {
	// remove the last active entry
	res, err := db.Exec("DELETE FROM entries WHERE end_ts IS NULL")
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n > 0 {
		fmt.Printf("Cancelled %d active entries\n", n)
	} else {
		fmt.Println("No active entries to cancel")
	}
	return nil
}

func cmdLog(db *sql.DB, args []string) error {
	// tt log <alias> <start> <end> [desc]
	if len(args) < 3 {
		return errors.New("usage: tt log <alias> <start> <end> [description]")
	}
	alias := args[0]
	startS := args[1]
	endS := args[2]
	desc := ""
	if len(args) > 3 {
		desc = strings.Join(args[3:], " ")
	}
	name, err := aliasResolve(db, alias)
	if err != nil {
		return err
	}
	st, err := parseTimeGuess(startS)
	if err != nil {
		return err
	}
	et, err := parseTimeGuess(endS)
	if err != nil {
		return err
	}
	if et.Before(st) {
		return errors.New("end time before start time")
	}
	_, err = db.Exec("INSERT INTO entries(alias, description, start_ts, end_ts) VALUES(?,?,?,?)", name, desc, st, et)
	if err != nil {
		return err
	}
	fmt.Printf("Added entry: %s %s–%s\n", name, st.Format("15:04"), et.Format("15:04"))
	return nil
}

func cmdList(db *sql.DB, args []string) error {
	rows, err := db.Query("SELECT id, alias, description, start_ts, end_ts FROM entries ORDER BY start_ts DESC LIMIT 200")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int
		var alias, desc string
		var st, et sql.NullString
		err := rows.Scan(&id, &alias, &desc, &st, &et)
		if err != nil {
			return err
		}
		start := st.String
		end := et.String
		if end == "" {
			fmt.Printf("[%d] %s - %s (running) %s\n", id, start, "-", alias)
		} else {
			// try parse times
			stt := start
			ett := end
			fmt.Printf("[%d] %s–%s %s - %s\n", id, stt, ett, alias, desc)
		}
	}
	return nil
}

func cmdEdit(db *sql.DB, args []string) error {
	// tt edit <id> --start 09:00 --end 10:00 --desc "..."
	if len(args) < 1 {
		return errors.New("usage: tt edit <id> [--start hh:mm] [--end hh:mm] [--desc text]")
	}
	id, err := strconv.Atoi(args[0])
	if err != nil {
		return err
	}
	var startStr, endStr, desc string
	for i := 1; i < len(args); i++ {
		switch args[i] {
		case "--start":
			if i+1 < len(args) {
				startStr = args[i+1]
				i++
			}
		case "--end":
			if i+1 < len(args) {
				endStr = args[i+1]
				i++
			}
		case "--desc":
			if i+1 < len(args) {
				desc = args[i+1]
				i++
			}
		default:
			// unknown, ignore
		}
	}
	if startStr != "" {
		if t, err := parseTimeGuess(startStr); err == nil {
			_, err = db.Exec("UPDATE entries SET start_ts = ? WHERE id = ?", t, id)
			if err != nil {
				return err
			}
		} else {
			return err
		}
	}
	if endStr != "" {
		if t, err := parseTimeGuess(endStr); err == nil {
			_, err = db.Exec("UPDATE entries SET end_ts = ? WHERE id = ?", t, id)
			if err != nil {
				return err
			}
		} else {
			return err
		}
	}
	if desc != "" {
		_, err = db.Exec("UPDATE entries SET description = ? WHERE id = ?", desc, id)
		if err != nil {
			return err
		}
	}
	fmt.Println("Edited entry", id)
	return nil
}

func cmdStatus(db *sql.DB, args []string) error {
	var id int
	var alias, desc, st string
	err := db.QueryRow("SELECT id, alias, description, start_ts FROM entries WHERE end_ts IS NULL ORDER BY start_ts DESC LIMIT 1").Scan(&id, &alias, &desc, &st)
	if err == sql.ErrNoRows {
		fmt.Println("No active tracking")
		return nil
	} else if err != nil {
		return err
	}
	start, _ := time.Parse(time.RFC3339Nano, st)
	dur := now().Sub(start)
	fmt.Printf("Currently tracking: %s (started %s, %s elapsed) - %s\n", alias, start.Format("15:04"), dur.Round(time.Minute), desc)
	return nil
}

func cmdReport(db *sql.DB, args []string) error {
	// tt report today | tt report 2025-08-12 | tt report --from 2025-08-01 --to 2025-08-07
	if len(args) == 0 || args[0] == "today" {
		t := now()
		start := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
		end := start.Add(24 * time.Hour)
		return reportRange(db, start, end)
	}
	// simple date parsing
	if args[0] == "--from" && len(args) >= 3 && args[2] == "--to" && len(args) >= 4 {
		from, err := time.Parse("2006-01-02", args[1])
		if err != nil {
			return err
		}
		to, err := time.Parse("2006-01-02", args[3])
		if err != nil {
			return err
		}
		// include full to day
		return reportRange(db, from, to.Add(24*time.Hour))
	}
	// single date
	if d, err := time.Parse("2006-01-02", args[0]); err == nil {
		return reportRange(db, d, d.Add(24*time.Hour))
	}
	return errors.New("usage: tt report [today|YYYY-MM-DD|--from YYYY-MM-DD --to YYYY-MM-DD]")
}

func reportRange(db *sql.DB, start, end time.Time) error {
	rows, err := db.Query("SELECT alias, description, start_ts, end_ts FROM entries WHERE start_ts >= ? AND start_ts < ? ORDER BY start_ts ASC", start, end)
	if err != nil {
		return err
	}
	defer rows.Close()
	total := time.Duration(0)
	for rows.Next() {
		var alias, desc, st, et sql.NullString
		err := rows.Scan(&alias, &desc, &st, &et)
		if err != nil {
			return err
		}
		if !st.Valid || !et.Valid {
			continue
		}
		stt, _ := time.Parse(time.RFC3339Nano, st.String)
		ett, _ := time.Parse(time.RFC3339Nano, et.String)
		dur := ett.Sub(stt)
		total += dur
		fmt.Printf("%s–%s %s - %s (%s)\n", stt.Format("15:04"), ett.Format("15:04"), alias.String, desc.String, dur.Round(time.Minute))
	}
	fmt.Printf("Total: %s\n", total.Round(time.Minute))
	return nil
}

func main() {
	db, err := ensureDB()
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	var rootCmd = &cobra.Command{
		Use:   "tt",
		Short: "Minimal CLI time tracker",
		Long:  "tt - Minimal CLI time tracker in Go",
	}

	var startCmd = &cobra.Command{
		Use:   "start <alias> [description]",
		Short: "Start tracking a task",
		Args:  cobra.MinimumNArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			if err := cmdStart(db, args); err != nil {
				fmt.Println("ERROR:", err)
			}
		},
	}

	var stopAt string
	var stopCmd = &cobra.Command{
		Use:   "stop",
		Short: "Stop tracking the current task",
		Run: func(cmd *cobra.Command, args []string) {
			argList := []string{}
			if stopAt != "" {
				argList = append(argList, "--at", stopAt)
			}
			if err := cmdStop(db, argList); err != nil {
				fmt.Println("ERROR:", err)
			}
		},
	}
	stopCmd.Flags().StringVar(&stopAt, "at", "", "Stop at specific time (HH:MM)")

	var cancelCmd = &cobra.Command{
		Use:   "cancel",
		Short: "Cancel any active timer without recording it",
		Run: func(cmd *cobra.Command, args []string) {
			if err := cmdCancel(db, args); err != nil {
				fmt.Println("ERROR:", err)
			}
		},
	}

	var logCmd = &cobra.Command{
		Use:   "log <alias> <start> <end> [description]",
		Short: "Add a retroactive entry",
		Args:  cobra.MinimumNArgs(3),
		Run: func(cmd *cobra.Command, args []string) {
			if err := cmdLog(db, args); err != nil {
				fmt.Println("ERROR:", err)
			}
		},
	}

	var listCmd = &cobra.Command{
		Use:   "list",
		Short: "List recent entries",
		Run: func(cmd *cobra.Command, args []string) {
			if err := cmdList(db, args); err != nil {
				fmt.Println("ERROR:", err)
			}
		},
	}

	var editStart, editEnd, editDesc string
	var editCmd = &cobra.Command{
		Use:   "edit <id>",
		Short: "Edit an existing entry",
		Args:  cobra.MinimumNArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			argList := []string{args[0]}
			if editStart != "" {
				argList = append(argList, "--start", editStart)
			}
			if editEnd != "" {
				argList = append(argList, "--end", editEnd)
			}
			if editDesc != "" {
				argList = append(argList, "--desc", editDesc)
			}
			if err := cmdEdit(db, argList); err != nil {
				fmt.Println("ERROR:", err)
			}
		},
	}
	editCmd.Flags().StringVar(&editStart, "start", "", "Edit start time (HH:MM)")
	editCmd.Flags().StringVar(&editEnd, "end", "", "Edit end time (HH:MM)")
	editCmd.Flags().StringVar(&editDesc, "desc", "", "Edit description")

	var aliasCmd = &cobra.Command{
		Use:   "alias <short> <name>",
		Short: "Create or update an alias",
		Args:  cobra.MinimumNArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			if err := cmdAlias(db, args); err != nil {
				fmt.Println("ERROR:", err)
			}
		},
	}

	var aliasesCmd = &cobra.Command{
		Use:   "aliases",
		Short: "List all aliases",
		Run: func(cmd *cobra.Command, args []string) {
			if err := cmdAliases(db); err != nil {
				fmt.Println("ERROR:", err)
			}
		},
	}

	var statusCmd = &cobra.Command{
		Use:   "status",
		Short: "Show the currently tracked task",
		Run: func(cmd *cobra.Command, args []string) {
			if err := cmdStatus(db, args); err != nil {
				fmt.Println("ERROR:", err)
			}
		},
	}

	var reportFrom, reportTo string
	var reportCmd = &cobra.Command{
		Use:   "report [today|YYYY-MM-DD|--from YYYY-MM-DD --to YYYY-MM-DD]",
		Short: "Show a report of tracked time",
		Args:  cobra.ArbitraryArgs,
		Run: func(cmd *cobra.Command, args []string) {
			argList := []string{}
			if reportFrom != "" && reportTo != "" {
				argList = append(argList, "--from", reportFrom, "--to", reportTo)
			} else if len(args) > 0 {
				argList = args
			}
			if err := cmdReport(db, argList); err != nil {
				fmt.Println("ERROR:", err)
			}
		},
	}
	reportCmd.Flags().StringVar(&reportFrom, "from", "", "Report from date (YYYY-MM-DD)")
	reportCmd.Flags().StringVar(&reportTo, "to", "", "Report to date (YYYY-MM-DD)")

	rootCmd.AddCommand(startCmd, stopCmd, cancelCmd, logCmd, listCmd, editCmd, aliasCmd, aliasesCmd, statusCmd, reportCmd)

	if err := rootCmd.Execute(); err != nil {
		fmt.Println("ERROR:", err)
		os.Exit(1)
	}
}
