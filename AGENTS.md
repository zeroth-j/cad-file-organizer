# Project Workflow Rules

## Auto-Build, Commit, and Push After Each Task
- Whenever a code or UI modification task is completed, automatically perform the following without waiting for separate instructions:
  1. Run tests: `go test -v ./...`
  2. Rebuild the Windows executable: `GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -ldflags="-H=windowsgui -s -w" -o dist/CADFileOrganizer.exe .`
     - `dist/CADFileOrganizer.exe` is tracked in Git and must stay in sync with source/web changes.
  3. Stage only the intended modified files and `dist/CADFileOrganizer.exe` (do not commit temporary backup files such as `dist/CADFileOrganizer.exe~`).
  4. Commit locally with a clear, concise message and push to `origin main`.
- Note: On Windows if `git` or `go` are not in `PATH`, use `C:\Program Files\Git\cmd\git.exe` and `C:\Program Files\Go\bin\go.exe`.
