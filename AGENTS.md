# Project Workflow Rules

## Auto-Build, Commit, and Push After Each Task
- Whenever a code or UI modification task is completed, automatically perform the following without waiting for separate instructions:
  1. **Bump the version** (patch for bug fixes, minor for new features) across `web/index.html` (`<title>`, `<h1>`, `.version-badge`), `app.rc`, `installer/CADFileOrganizer.iss`, and `README.md`. Do NOT overwrite a previous versioned executable or installer filename.
  2. Run tests: `go test -v ./...`
  3. Rebuild the Windows executables:
     - `GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -ldflags="-H=windowsgui -s -w" -o dist/CADFileOrganizer_v<version>.exe .`
     - Keep `dist/CADFileOrganizer.exe` synced with the latest build (tracked in Git).
     - Rebuild `dist/CADFileOrganizer_v<version>_Setup.exe` via Inno Setup (`ISCC.exe installer/CADFileOrganizer.iss`).
  4. Stage only the intended modified files and built release artifacts (do not commit temporary backup files such as `dist/CADFileOrganizer.exe~`).
  5. Commit locally with a clear, concise message and push to `origin main`.
- Note: On Windows if `git` or `go` are not in `PATH`, use `C:\Program Files\Git\cmd\git.exe` and `C:\Program Files\Go\bin\go.exe`.
