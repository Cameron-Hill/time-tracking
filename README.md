# tt - Minimal CLI Time Tracker

`tt` is a fast, minimal, and flexible command-line time tracking tool written in Go. It allows you to quickly record the time you spend on tasks with minimal disruption to your workflow. It supports live tracking with start/stop commands, retroactive logging, aliases for common tasks, and easy editing of past entries.

Data is stored in an SQLite database located at `~/.tt/tt.db`.

## Features

- **Minimal commands** for quick time tracking.
- **Aliases** for frequently-used tasks.
- **Proactive and retroactive** tracking modes.
- **Editable entries** to fix mistakes or add detail.
- **Reports** to summarize your time usage.

## Installation

```bash
go build -o tt tt.go
mv tt /usr/local/bin/ # or anywhere in your PATH
```

## Usage

```bash
tt <command> [arguments]
```

## Commands Overview

### start

Start tracking a task.

```bash
tt start <alias> [description]
```

Example:

```bash
tt start m "Daily standup"
```

### stop

Stop tracking the current task.

```bash
tt stop [--at HH:MM]
```

Example:

```bash
tt stop --at 14:30
```

### cancel

Cancel any active timer without recording it.

```bash
tt cancel
```

### log

Add a retroactive entry.

```bash
tt log <alias> <start> <end> [description]
```

Example:

```bash
tt log cf 09:30 10:15 "Code review"
```

### list

List recent entries.

```bash
tt list
```

### edit

Edit an existing entry.

```bash
tt edit <id> [--start HH:MM] [--end HH:MM] [--desc text]
```

### alias

Create or update an alias.

```bash
tt alias <short> <name>
```

Remove an alias:

```bash
tt alias rm <short>
```

### aliases

List all aliases.

```bash
tt aliases
```

### status

Show the currently tracked task.

```bash
tt status
```

### report

Show a report of tracked time.

```bash
tt report today
```

Or for a specific date:

```bash
tt report YYYY-MM-DD
```

Or for a range:

```bash
tt report --from YYYY-MM-DD --to YYYY-MM-DD
```

## Example Workflow

```bash
tt alias m meeting_projectX
tt start m "Daily standup"
tt stop
tt log cf 10:00 11:30 "Feature development"
tt list
tt edit 3 --desc "Refactored login service"
tt report today
```

## Testing Strategy

To ensure the reliability of `tt`, tests can be implemented using Go’s built-in `testing` package. Recommended practices include:

- **Temporary SQLite database**: For each test, create a temporary database file to avoid interfering with real data.
- **Mocking time**: Replace `time.Now()` calls with a mockable function so tests can assert on exact timestamps.
- **Command isolation**: Test each command function (`cmdStart`, `cmdStop`, `cmdLog`, etc.) in isolation by providing controlled input arguments and verifying expected database changes.
- **End-to-end tests**: Simulate running CLI commands end-to-end using a temporary environment to verify output and side effects.

Example test setup snippet:

```go
func setupTestDB(t *testing.T) (*sql.DB, func()) {
    tmpfile := filepath.Join(os.TempDir(), fmt.Sprintf("tt_test_%d.db", time.Now().UnixNano()))
    db, err := sql.Open("sqlite3", tmpfile)
    if err != nil {
        t.Fatal(err)
    }
    if err := migrate(db); err != nil {
        t.Fatal(err)
    }
    cleanup := func() { db.Close(); os.Remove(tmpfile) }
    return db, cleanup
}
```

## License

MIT
