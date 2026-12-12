#!/usr/bin/env python3
"""Automated tests for Taking Public Transit in Portugal (guide + maps).

Run:  python3 test_guide.py            (from ~/workspace/transit-guide)
      python3 -m unittest test_guide -v

Covers the regressions Joop caught by eye on 12 Dec 2026:
map geometry (Fertagus not via Rossio/Cais, Cacilhas MTS-only, Azambuja
anchored, CP Guarda-Covilhã/Oeste/Entroncamento/Pinhal Novo, Beja clear of
Albufeira, broad Mar da Palha + Barreiro peninsula, Algés boat), label
overlap/distance/clipping on every map, PDF pagination (empty pages,
orphan headings, table-header orphans, text overflow), content (TTSL
table incl. Algés boat, key fares, pill colours, EN/PT/ES parity).
Stdlib + pdftotext/pdfinfo only.
"""
import ast, math, pathlib, re, subprocess, unittest
import xml.etree.ElementTree as ET

ROOT = pathlib.Path(__file__).parent
OUT = pathlib.Path.home() / "workspace/your_files"
NS = "{http://www.w3.org/2000/svg}"
MAPS = ["lisbon-metro-map", "lisbon-suburban-map", "porto-map", "cp-map",
        "interurban-map", "aml-map", "amp-map"]


def consts(filename):
    """Top-level literal assignments from a generator script (no exec)."""
    tree = ast.parse((ROOT / filename).read_text())
    out = {}
    for node in tree.body:
        if isinstance(node, ast.Assign) and len(node.targets) == 1 \
                and isinstance(node.targets[0], ast.Name):
            try:
                out[node.targets[0].id] = eval(compile(ast.Expression(node.value),
                    filename, 'eval'), {'__builtins__': {}}, dict(out))
            except Exception:
                pass
    return out


def svg_texts(name):
    """(text, bbox) per <text>; bbox estimated: 0.55em/char, anchor-aware."""
    root = ET.parse(ROOT / f"{name}.svg").getroot()
    vb = [float(v) for v in root.get("viewBox").split()]
    items = []
    for el in root.iter(NS + "text"):
        text = "".join(el.itertext()).strip()
        if not text:
            continue
        x, y = float(el.get("x", 0)), float(el.get("y", 0))
        size = float(el.get("font-size", 16))
        w = (0.54 if el.get("font-weight") == "bold" else 0.48) * size * len(text)
        anchor = el.get("text-anchor", "start")
        x0 = x - w / 2 if anchor == "middle" else x - w if anchor == "end" else x
        items.append((text, (x0, y - size, x0 + w, y + 0.25 * size), size,
                      el.get("font-weight") == "bold"))
    circles = [(float(c.get("cx")), float(c.get("cy")))
               for c in root.iter(NS + "circle")]
    return vb, items, circles, root


def overlap(a, b):
    dx = min(a[2], b[2]) - max(a[0], b[0])
    dy = min(a[3], b[3]) - max(a[1], b[1])
    return dx, dy


class MapGeometry(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.c = consts("make_maps_geo.py")

    def test_fertagus_not_via_rossio_or_cais(self):
        fert = self.c["FERTAGUS"]
        for bad in [(-9.140, 38.714), (-9.144, 38.706)]:  # Rossio, Cais do Sodré
            self.assertNotIn(bad, fert)
        # order: Roma-Areeiro ... bridge west of centre ... Pragal ... Setúbal
        self.assertEqual(fert[0], (-9.133, 38.743))
        self.assertEqual(fert[-1], (-8.888, 38.523))
        lons = [p[0] for p in fert[3:7]]
        self.assertTrue(all(lon < -9.16 for lon in lons), "bridge crossing west")

    def test_cacilhas_mts_only(self):
        self.assertNotIn((-9.148, 38.687), self.c["FERTAGUS"])
        src = (ROOT / "make_maps_geo.py").read_text()
        self.assertIn("ferry · MTS only", src)

    def test_azambuja_anchored_terminus(self):
        self.assertEqual(self.c["AZAMBUJA"][0], (-8.869, 39.069))
        _, items, circles, _ = svg_texts("lisbon-suburban-map")
        label = next(b for t, b, *_ in items if t == "Azambuja")
        cx, cy = label[0] + 5, (label[1] + label[3]) / 2
        d = min(math.hypot(cx - x, cy - y) for x, y in circles)
        self.assertLess(d, 130, "Azambuja label floats away from its station")

    def test_sintra_through_running_and_shared(self):
        sintra, shared = self.c["SINTRA"], self.c["SHARED"]
        self.assertIn((-9.099, 38.768), sintra)          # Oriente
        self.assertEqual(sintra[-1], (-9.024, 38.892))   # Alverca
        self.assertTrue(set(shared) <= set(self.c["AZAMBUJA"]))

    def test_mira_sintra_melecas_connector(self):
        src = (ROOT / "make_maps_geo.py").read_text()
        self.assertIn("Mira-Sintra-Meleças", src)
        self.assertIn("Linha do Oeste", src)

    def test_cp_connections(self):
        c = self.c
        # Guarda via Covilhã down to Entroncamento
        self.assertEqual(c["BEIRA_BAIXA"][0], (-8.47, 39.46))   # Entroncamento
        self.assertEqual(c["BEIRA_BAIXA"][-1], (-7.27, 40.54))  # Guarda
        self.assertIn((-7.50, 40.28), c["BEIRA_BAIXA"])         # Covilhã
        # Oeste: Caldas da Rainha through Figueira to Coimbra
        self.assertIn((-9.13, 39.40), c["OESTE"])               # Caldas
        self.assertIn((-8.87, 40.15), c["OESTE"])               # Figueira
        self.assertEqual(c["OESTE"][-1], (-8.43, 40.21))        # Coimbra
        _, items, _, _ = svg_texts("cp-map")
        labels = {t for t, *_ in items}
        for needed in ["Entroncamento", "Pinhal Novo", "Guarda", "Covilhã",
                       "Caldas da Rainha", "Beja", "Albufeira"]:
            self.assertIn(needed, labels)

    def test_beja_clear_of_albufeira(self):
        _, items, _, _ = svg_texts("cp-map")
        beja = next(b for t, b, *_ in items if t == "Beja")
        alb = next(b for t, b, *_ in items if t == "Albufeira")
        dx, dy = overlap(beja, alb)
        self.assertTrue(dx <= 2 or dy <= 2, f"Beja covers Albufeira {dx:.0f}x{dy:.0f}")

    def test_estuary_and_barreiro_peninsula(self):
        src = (ROOT / "make_maps_geo.py").read_text()
        for needle in ["Mar da Palha", "Baía do Seixal", "Barreiro peninsula"]:
            self.assertIn(needle, src)
        _, items, _, root = svg_texts("lisbon-suburban-map")
        labels = {t for t, *_ in items}
        self.assertIn("Mar da Palha", labels)
        self.assertIn("Baía do Seixal", labels)
        polys = [el for el in root.iter(NS + "polygon")
                 if el.get("fill") == "#DCEEF7"]
        self.assertTrue(polys, "estuary must be a filled water polygon")
        # Barreiro station at the peninsula tip, ferry ends there
        self.assertEqual(self.c["SADO"][0], (-9.072, 38.666))

    def test_alges_boat_on_map(self):
        src = (ROOT / "make_maps_geo.py").read_text()
        for needle in ["ALGES_PIER", "TRAFARIA", "PORTO_BRANDAO", "Algés trial"]:
            self.assertIn(needle, src)
        _, items, _, _ = svg_texts("lisbon-suburban-map")
        labels = {t for t, *_ in items}
        for needed in ["Algés", "Trafaria", "Porto", "Brandão", "Belém"]:
            self.assertIn(needed, labels)


class MapLabels(unittest.TestCase):
    def test_no_label_overlaps(self):
        for name in MAPS:
            _, items, _, _ = svg_texts(name)
            for i, (t1, b1, *_ ) in enumerate(items):
                for t2, b2, *_ in items[i + 1:]:
                    dx, dy = overlap(b1, b2)
                    # tolerate hairline touches from the 0.55em estimate
                    self.assertTrue(dx <= 6 or dy <= 4,
                        f"{name}: {t1!r} overlaps {t2!r} by {dx:.0f}x{dy:.0f}px")

    def test_labels_inside_canvas(self):
        for name in MAPS:
            vb, items, _, _ = svg_texts(name)
            for text, (x0, y0, x1, y1), *_ in items:
                self.assertGreaterEqual(x0, -2, f"{name}: {text!r} clipped left")
                self.assertLessEqual(x1, vb[2] + 2, f"{name}: {text!r} clipped right")
                self.assertGreaterEqual(y0, -2, f"{name}: {text!r} clipped top")
                self.assertLessEqual(y1, vb[3] + 2, f"{name}: {text!r} clipped bottom")

    def test_bold_labels_near_a_station(self):
        # station/hub labels (bold, >=15pt) must sit near a station circle,
        # not float far away. Titles/legends/diagram boxes exempt by map.
        for name in ["lisbon-metro-map", "lisbon-suburban-map", "porto-map",
                     "cp-map", "interurban-map"]:
            _, items, circles, _ = svg_texts(name)
            for text, (x0, y0, x1, y1), size, bold in items:
                if not bold or size < 15 or y1 < 110:  # title/subtitle zone
                    continue
                if text.startswith(("CP ", "Sintra+", "Linha")):
                    continue  # direction/corridor labels, not stations
                cx, cy = (x0 + x1) / 2, (y0 + y1) / 2
                # distance from label bbox edge to nearest station
                d = min(math.hypot(max(x0 - x, 0, x - x1),
                                   max(y0 - y, 0, y - y1)) for x, y in circles)
                self.assertLess(d, 85,
                    f"{name}: label {text!r} floats {d:.0f}px from any station")


class Content(unittest.TestCase):
    def md(self, lang):
        return (ROOT / f"guide-{lang}.md").read_text()

    def test_language_parity(self):
        counts = {}
        for lang in "en pt es".split():
            counts[lang] = len(re.findall(r"^#{1,3} ", self.md(lang), re.M))
        self.assertEqual(len(set(counts.values())), 1, f"heading parity {counts}")

    def test_ttsl_table_incl_alges(self):
        for lang in "en pt es".split():
            md = self.md(lang)
            self.assertIn("Pedrouços", md, lang)
            row = next(ln for ln in md.splitlines()
                       if "Pedrouços" in ln and ln.startswith("|"))
            self.assertIn("€1.50", row, lang)
            for route in ["Cacilhas", "Barreiro", "Seixal", "Montijo", "Trafaria"]:
                self.assertIn(route, md, f"{lang} {route}")

    def test_key_facts_present(self):
        en = self.md("en")
        for needle in ["€40", "Passe Ferroviário Verde", "€20 for 30 days",
                       "MobiCascais", "4600", "3025", "2725", "Caneças",
                       "Cristo Rei", "Bertrand", "Mira-Sintra"]:
            self.assertIn(needle, en)

    def test_pill_colours(self):
        c = consts("build.py")
        self.assertEqual(c["ROUTE_COLORS"]["4600"], "#C61D23")  # CMet Longa red
        self.assertEqual(c["ROUTE_COLORS"]["3001"], "#3D85C6")  # Próxima blue
        self.assertEqual(c["ROUTE_COLORS"]["2801"], "#FDB71A")  # Rápida yellow
        self.assertEqual(c["CARRIS_COLORS"]["208"], "#1A2E6E")  # Madrugada
        self.assertEqual(c["CARRIS_COLORS"]["15E"], "#D6006D")  # Ocidental
        self.assertEqual(c["TCB_COLORS"]["3"], "#F2CB13")


def pdf_pages(lang):
    pdf = OUT / f"transit-guide-portugal-{lang}.pdf"
    info = subprocess.run(["pdfinfo", str(pdf)], capture_output=True, text=True)
    pages = int(re.search(r"Pages:\s+(\d+)", info.stdout).group(1))
    text = subprocess.run(["pdftotext", "-layout", str(pdf), "-"],
                          capture_output=True, text=True).stdout
    return pages, text.split("\f")


class PdfPagination(unittest.TestCase):
    def test_page_counts_sane(self):
        for lang in "en pt es".split():
            pages, _ = pdf_pages(lang)
            self.assertTrue(40 <= pages <= 60, f"{lang}: {pages}pp")

    def test_no_empty_pages(self):
        for lang in "en pt es".split():
            _, pages = pdf_pages(lang)
            for i, page in enumerate(pages[:-1], 1):
                self.assertGreater(len(page.strip()), 30,
                                   f"{lang} p{i} almost empty")

    def test_no_orphan_headings_or_table_headers(self):
        for lang in "en pt es".split():
            headings = {h.strip() for h in
                        re.findall(r"^#{1,3} (.+)", (ROOT / f"guide-{lang}.md").read_text(), re.M)}
            _, pages = pdf_pages(lang)
            for i, page in enumerate(pages[:-1], 1):
                lines = [ln.strip() for ln in page.splitlines() if ln.strip()]
                if not lines:
                    continue
                last = lines[-1].strip(" ")
                self.assertNotIn(last, headings,
                                 f"{lang} p{i}: orphan heading {last!r}")
                self.assertFalse(last.startswith("|"),
                                 f"{lang} p{i}: table row orphaned at page end")

    def test_no_text_overflow(self):
        # every word bbox inside the 5x8in page (360x576pt)
        for lang in "en pt es".split():
            pdf = OUT / f"transit-guide-portugal-{lang}.pdf"
            out = subprocess.run(["pdftotext", "-bbox", str(pdf), "-"],
                                 capture_output=True, text=True).stdout
            for m in re.finditer(r'xMax="([\d.]+)" yMax="([\d.]+)"', out):
                self.assertLessEqual(float(m.group(1)), 362, f"{lang} word overflow x")
                self.assertLessEqual(float(m.group(2)), 578, f"{lang} word overflow y")


if __name__ == "__main__":
    unittest.main(verbosity=2)
