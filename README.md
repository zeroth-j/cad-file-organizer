# CAD · CAM · CAE 파일 정리기

Windows 11용 단일 실행파일(`.exe`)로 동작하는 CAD/CAM/CAE 파일 자동 정리 도구입니다.

## 주요 기능
- **폴더 분류 구조 자유 조합**: 업체별 / 날짜별 / 분야별(CAD · CAM · CAE · 도면) / 확장자별 / 기존 폴더 구조 유지
- **업체 키워드 규칙 관리**: 한국어/영문 키워드 매핑 및 `config.json` 자동 저장
- **중복 파일 탐지 (SHA-256)**: 동일 크기 파일만 해싱하여 최신/원본/짧은 경로 기준으로 유지
- **더미 · 임시 파일 정리**: 0 Byte, `~$*`, `.tmp`, `.bak`, `.dwl`, `.ac$`, Creo `trail.txt.*`, CAE 중간/로그 파일, OS 캐시, 사용자 지정 패턴
- **안전 장치 & 복원**: 미리보기 스캔(Dry-run), `_정리보관함` 안전 이동(또는 영구 삭제), 실행 기록 기반 1클릭 복원(Undo)

## Windows 11에서 실행
[Releases](https://github.com/zeroth-j/cad-file-organizer/releases)에서 `CADFileOrganizer.exe`를 받아 더블클릭하면 실행됩니다.

## 개발 및 빌드
```powershell
# 테스트 실행
go test -v ./...

# Windows 11 단일 GUI 실행파일 빌드
$env:GOOS="windows"
$env:GOARCH="amd64"
$env:CGO_ENABLED="0"
go build -ldflags="-H=windowsgui -s -w" -o dist/CADFileOrganizer_v1.3.1.exe .
```
