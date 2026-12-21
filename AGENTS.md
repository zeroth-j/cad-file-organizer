# Project Workflow Rules

## Auto-Build, Commit, and Push After Each Task
- Whenever a code or UI modification task is completed, automatically perform the following without waiting for separate instructions:
  1. **Bump the version** (patch for bug fixes, minor for new features) across `web/index.html` (`<title>`, `<h1>`, `.version-badge`), `app.rc`, `winres/winres.json`, `installer/CADFileOrganizer.iss`, and `README.md`. Do NOT overwrite a previous versioned executable or installer filename.
  2. Regenerate Windows embedded resources (icon + `FileVersion`/`ProductVersion`):
     - `"$env:LOCALAPPDATA\Programs\go-winres\go-winres.exe" make --in winres/winres.json --arch amd64`
  3. Run tests: `go test -v ./...`
  4. Rebuild the Windows executables:
     - `GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -ldflags="-H=windowsgui -s -w" -o dist/CADFileOrganizer_v<version>.exe .`
     - Keep `dist/CADFileOrganizer.exe` synced with the latest build (tracked in Git).
     - Rebuild `dist/CADFileOrganizer_v<version>_Setup.exe` via Inno Setup (`ISCC.exe installer/CADFileOrganizer.iss`).
  5. **Update the PDF user manual** to `docs/CADFileOrganizer_v<version>_Manual.pdf` with updated version strings, latest UI screenshots (if UI changed), and any new/changed feature descriptions. Do NOT overwrite a previous versioned manual.
  6. Stage only the intended modified files and built release artifacts (do not commit temporary backup files such as `dist/CADFileOrganizer.exe~`).
  7. Commit locally with a clear, concise message and push to `origin main`.
- Note: On Windows if `git` or `go` are not in `PATH`, use `C:\Program Files\Git\cmd\git.exe` and `C:\Program Files\Go\bin\go.exe`.
