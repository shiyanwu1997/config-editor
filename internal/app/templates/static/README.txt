This directory holds static assets bundled into the binary via go:embed.
Phase 6 of the refactor will populate it with:
- app.css         (all UI styles)
- app.js          (all UI logic, ES module)
- vendor/codemirror/5.65.18/  (CodeMirror 5 library bundled locally)
- vendor/diff.js                (small diff library for save/replace previews)
