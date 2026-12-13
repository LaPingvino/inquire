# 111 — Pill images in table cell panic (InQuire 0.23.0)

Many inline SVG pill images in one table cell, separated by spaces
(no commas), panic render: nil pointer in
typeset.(*pdfWriter).pieces (pdf_write.go:1632) via
naturalColumns/columnWidths (table.go:122/64).

Repro: `inquire render repro.dj -o out.pdf` (12 pills, one cell).
Single pill in a cell renders fine. Guide workaround: plain line
numbers in hub tables, commas kept between pills elsewhere.

Wanted: render (wrap pills in cell) or a check error, never panic.
