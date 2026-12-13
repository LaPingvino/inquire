#!/usr/bin/env python3
"""Coverage maps: roughly correct municipality polygons (Joop
13 Dec 2026: squares -> polygons), simplified OSM boundaries
(geo_polygons.py, ODbL). Fill = CMet area / Unir lot; river as a
band. Polygons emitted main-part-first in test order
(test_coverage_borders.py)."""
import pathlib
from geo_polygons import parts, centroid, projector, text, polygon_el
ROOT = pathlib.Path(__file__).parent
NAVY, GREY = "#1A4478", "#555555"

def render(fname, title, sub, tiles, legend, river, river_name, label_xy=None):
    label_xy = label_xy or {}
    allpts = [p for n, _, _ in tiles for _, r in parts(n) for p in r]
    W, top = 640, 104
    proj, mh = projector(allpts, W, top)
    H = top + mh + 64
    s = [f'<svg xmlns="http://www.w3.org/2000/svg" width="620" height="{round(620*H/W)}" viewBox="0 0 {W} {H:.0f}">',
         '<rect width="100%" height="100%" fill="#FFFFFF"/>',
         text(36, 50, title, 31, fill=NAVY, anchor="start"),
         text(36, 82, sub, 16, False, GREY, "start")]
    mains, extras, labels = [], [], []
    for name, label, colour in tiles:
        ps = parts(name)
        for i, (_, ring) in enumerate(ps):
            (mains if i == 0 else extras).append(polygon_el(ring, proj, colour))
        cx, cy = proj(centroid(ps[0][1])); dx, dy = label_xy.get(name, (0, 0))
        if name == "Montijo" and len(ps) > 1:
            cents = sorted((centroid(r) for _, r in ps[:2]))
            wx, wy = proj(cents[0]); ex, ey = proj(cents[1])
            labels.append(text(wx, wy, "Montijo", 13))
            labels.append(text(ex, ey, "Montijo (Canha)", 12))
        else:
            labels.append(text(cx+dx, cy+dy, label, 13 if len(label) > 9 else 15))
    s += mains + extras
    if river:
        pts = " ".join(f"{x:.0f},{y:.0f}" for x, y in (proj(p) for p in river))
        s.append(f'<polyline points="{pts}" fill="none" stroke="#A9CFE8" stroke-width="13" stroke-opacity="0.75" stroke-linecap="round"/>')
        rx, ry = proj(river[len(river)//2]); s.append(text(rx, ry-12, river_name, 16, False, "#2E6B8A"))
    s += labels
    lx, ly = 36, H-38
    for colour, lab in legend:
        s.append(f'<rect x="{lx}" y="{ly}" width="26" height="18" fill="{colour}" fill-opacity="0.4" stroke="{colour}" stroke-width="2.5"/>')
        s.append(text(lx+32, ly+15, lab, 16, False, anchor="start")); lx += 46 + 11*len(lab)
    s.append(text(36, H-8, "Boundaries © OpenStreetMap contributors (ODbL), simplified", 11, False, GREY, "start"))
    s.append('</svg>'); (ROOT/fname).write_text(''.join(s)); print('wrote', fname)

A1,A2,LIS,A3,A4 = "#3D85C6","#C61D23","#1A4478","#00A651","#E8A000"
aml = [("Sintra","Sintra",A1),("Cascais","Cascais",A1),("Oeiras","Oeiras",A1),
 ("Amadora","Amadora",A1),("Mafra","Mafra",A2),("Loures","Loures",A2),
 ("Odivelas","Odivelas",A2),("V. F. Xira","V. F. Xira",A2),("Lisboa","Lisboa",LIS),
 ("Almada","Almada",A3),("Seixal","Seixal",A3),("Sesimbra","Sesimbra",A3),
 ("Barreiro","Barreiro",A4),("Moita","Moita",A4),("Montijo","Montijo",A4),
 ("Alcochete","Alcochete",A4),("Palmela","Palmela",A4),("Setúbal","Setúbal",A4)]
TEJO = [(-9.33,38.685),(-9.30,38.685),(-9.20,38.695),(-9.145,38.70),(-9.10,38.715),
        (-9.05,38.75),(-9.01,38.80),(-8.985,38.87),(-8.96,38.95),(-8.93,39.02)]
render("aml-map.svg","AML coverage areas","One shape per municipality — fill = CMet area",aml,
 [(A1,"Área 1"),(A2,"Área 2"),(LIS,"Lisboa"),(A3,"Área 3"),(A4,"Área 4")],TEJO,"Rio Tejo",
 {"Odivelas":(18,-8),"Amadora":(-16,6),"Lisboa":(-6,16),"Barreiro":(6,30),"Moita":(20,16),"Seixal":(-20,18),"Almada":(-4,-6),"Alcochete":(14,0),
  "Sesimbra":(-16,10),"Setúbal":(8,14)})
UT1,UT2,UT3,UT4,UT5,STCP = "#06D6A0","#FBB03A","#3D85C6","#A4BF62","#BB3E96","#003DA5"
amp = [("Póvoa","Póvoa",UT3),("V. do Conde","V. do Conde",UT3),("Trofa","Trofa",UT1),
 ("S. Tirso","S. Tirso",UT2),("Maia","Maia",UT1),("Matosinhos","Matosinhos",UT1),
 ("Porto","Porto",STCP),("Valongo","Valongo",UT2),("Gondomar","Gondomar",UT2),
 ("Gaia","Gaia",UT4),("Espinho","Espinho",UT4),("Feira","Feira",UT5),
 ("S. J. Madeira","S. J. Madeira",UT5),("O. Azeméis","O. Azeméis",UT5),
 ("V. Cambra","V. Cambra",UT5),("Arouca","Arouca",UT5),("Paredes","Paredes",UT2)]
DOURO = [(-8.67,41.145),(-8.60,41.14),(-8.52,41.145),(-8.46,41.152),
         (-8.40,41.16),(-8.35,41.165)]
render("amp-map.svg","AMP coverage area","One shape per municipality — fill = Unir lot (Porto = STCP)",amp,
 [(UT1,"UT1"),(UT2,"UT2"),(UT3,"UT3"),(UT4,"UT4"),(UT5,"UT5"),(STCP,"STCP")],DOURO,"Rio Douro",
 {"Espinho":(16,0),"S. J. Madeira":(10,0),"Matosinhos":(-8,0)})
