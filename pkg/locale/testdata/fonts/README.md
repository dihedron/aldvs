# Font fixtures of the locale tests

`NotoSansCJKsc-Subset.otf` draws Chinese, for the tests that show a language
pack the embedded fonts cannot draw (`internal/command/document/scripts_test.go`).
It is a subset of Noto Sans CJK SC (Regular) with the printable ASCII
characters, the characters of `../lang/zh-CN.yaml` and a few more, 35 KB, made
with galley's own subsetter:

    go run ./tools/subsetfont -font NotoSansCJK-Regular.ttc -index 2 \
        -text "中文文档测试标题段落说明汉字，。！？：；（）、" \
        -o pkg/locale/testdata/fonts/NotoSansCJKsc-Subset.otf \
        pkg/locale/testdata/lang/zh-CN.yaml

(`-index 2` is the SC face of the Debian/Ubuntu `fonts-noto-cjk` collection.)
The font is under the SIL Open Font License 1.1 (`OFL.txt`).

Arabic and Hebrew fixtures are in `testdata/fonts` at the root of the
repository.
