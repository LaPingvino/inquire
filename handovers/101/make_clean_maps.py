#!/usr/bin/env python3
"""Clean schematic redraws (Joop 12 Dec 2026: 'the two local CP maps
and the bus map are still messy').

Lisbon suburban+ferries, CP Porto, interurban buses: hand schematics
with an expanded centre, labels placed clear of lines, no floating
labels, small legends. Topology assertions stay in the InqWire specs
(maps/*-inqwire.toml, checked by render_inqwire_maps.py / tests);
these SVGs are the legible rendering at pocket size.
"""
import pathlib
ROOT = pathlib.Path(__file__).parent
NAVY, GREY, GREEN, WINE, BLUE, RED = "#1A4478", "#555555", "#007A33", "#8E1C4A", "#3D85C6", "#C61D23"
WATER = "#DCEEF7"

def text(x, y, s, size=21, bold=True, anchor="start", fill="#1A1A1A", halo=True):
    h = ' stroke="#FFFFFF" stroke-width="5" paint-order="stroke"' if halo else ""
    w = ' font-weight="bold"' if bold else ""
    return (f'<text x="{x}" y="{y}" font-family="sans-serif" font-size="{size}"'
            f'{w} fill="{fill}" text-anchor="{anchor}"{h}>{s}</text>')

def line(pts, color, width=7, dash=""):
    d = f' stroke-dasharray="{dash}"' if dash else ""
    p = " ".join(f"{x},{y}" for x, y in pts)
    return (f'<polyline points="{p}" fill="none" stroke="{color}" '
            f'stroke-width="{width}" stroke-linecap="round" stroke-linejoin="round"{d}/>')

def dot(x, y, r=8):
    return f'<circle cx="{x}" cy="{y}" r="{r}" fill="#FFFFFF" stroke="#1A1A1A" stroke-width="3"/>'

def head(title, sub, w, h):
    return [f'<svg xmlns="http://www.w3.org/2000/svg" width="620" height="{round(620*h/w)}" viewBox="0 0 {w} {h}">',
            '<rect width="100%" height="100%" fill="#FFFFFF"/>',
            text(36, 54, title, 33, fill=NAVY, halo=False),
            text(36, 88, sub, 18, bold=False, fill=GREY, halo=False)]

def legend(items, x=36, y=0):
    out, cx = [], x
    for color, label, dash in items:
        out.append(line([(cx, y - 6), (cx + 38, y - 6)], color, 7, dash))
        out.append(text(cx + 46, y, label, 18, bold=False, halo=False))
        cx += 46 + 11 * len(label) + 26
    return out

def save(name, parts):
    (ROOT / name).write_text("".join(parts) + "</svg>")
    print("wrote", name)

# ---------------------------------------------------------------- Lisbon
def lisbon():
    """CP Lisboa redesign (Joop 12 Dec: 'CP Lisboa is not amazing';
    CP Porto much better, bus acceptable). Structure after the
    operators' own diagrams, adapted, not copied: Fertagus official
    map = one spine, short Cintura segment in Lisbon, bridge as an
    explicit labelled crossing, evenly spaced south stations,
    intermodal badges; TTSL diagram = ferry routes fanning between
    two aligned banks over a stylised estuary. Fixes vs previous:
    Cascais line no longer drawn into Santa Apolonia (terminus Cais
    do Sodre), Fertagus station order Roma-Entrecampos-Sete Rios-
    Campolide-bridge, Oeste branch actually at Mira-Sintra-Melecas,
    Seixal + Montijo ferries added, shared corridors as parallel
    offset lines (Sintra/Fertagus Cintura, Sintra+Azambuja thick
    trunk, Fertagus/Sado Pinhal Novo-Setubal)."""
    s = head("Suburban trains + ferries",
             "Schematic — centre expanded, key stations only", 800, 1100)
    # Tagus estuary: north shore, Mar da Palha east, Barreiro
    # peninsula tongue, Baia do Seixal notch, south shore west.
    s.append(f'<polygon fill="{WATER}" points="0,605 170,595 320,585 500,580 '
             f'610,565 665,475 705,365 800,300 800,560 745,600 740,660 715,765 640,745 '
             f'618,700 602,640 578,618 552,640 535,715 500,730 462,668 '
             f'430,645 380,678 300,700 215,692 120,715 0,700"/>')
    s.append(text(700, 578, "Mar da Palha", 19, bold=False, anchor="middle", fill=BLUE))
    s.append(text(742, 415, "Rio Tejo", 19, bold=False, anchor="middle", fill=BLUE))
    s.append(text(455, 738, "Baía do Seixal", 16, bold=False, anchor="middle", fill=BLUE))
    s.append(text(85, 678, "Rio Tejo", 18, bold=False, anchor="middle", fill=BLUE))
    # --- rail lines (parallel offsets on shared corridors) ---
    # Sintra: Sintra-Mira-Cacem-Sete Rios-Entrecampos-Roma-Oriente-Alverca
    s.append(line([(80,235),(175,275),(250,320),(370,380),(460,345),(545,370),(605,335),(640,300),(675,215)], GREEN))
    # Azambuja: Santa Apolonia-Braco-Oriente, then shared trunk thick
    s.append(line([(625,475),(605,335),(640,300)], GREEN))
    s.append(line([(640,300),(675,215)], GREEN, 12))                    # Sintra+Azambuja shared
    s.append(line([(675,215),(700,140),(720,70)], GREEN))               # to Azambuja
    s.append(line([(175,275),(145,175)], GREEN, 5))                     # Oeste at Mira
    # Rossio branch: Sete Rios-Campolide-Rossio
    s.append(line([(370,380),(365,465),(470,470)], GREEN))
    # Cascais coast, terminus Cais do Sodre (NOT Santa Apolonia)
    s.append(line([(60,560),(150,575),(235,560),(320,550),(430,545)], GREEN))
    # Fertagus spine: Roma-Entrecampos-Sete Rios (offset below Sintra),
    # Campolide, bridge, Pragal-Corroios-Pinhal Novo-Setubal
    s.append(line([(545,382),(460,357),(372,392),(377,465),(340,705),(365,790),(450,818),(540,830),(620,960)], WINE))
    # Sado: Barreiro-Pinhal Novo, then parallel to Setubal
    s.append(line([(560,690),(520,762),(540,830)], GREEN))
    s.append(line([(552,838),(632,958)], GREEN))
    # --- ferries (TTSL fan between the banks) ---
    s.append(line([(430,545),(430,645)], BLUE, 5, "2 9"))               # Cais-Cacilhas
    s.append(line([(575,545),(560,690)], BLUE, 5, "2 9"))               # Terreiro-Barreiro
    s.append(line([(430,560),(655,758)], BLUE, 4, "2 9"))               # Cais-Seixal
    s.append(line([(445,535),(765,630)], BLUE, 4, "2 9"))               # Cais-Montijo
    s.append(line([(320,550),(290,705)], BLUE, 5, "2 9"))               # Belem-Porto Brandao
    s.append(line([(290,705),(200,695)], BLUE, 5, "2 9"))               # Porto Brandao-Trafaria
    s.append(line([(200,695),(235,560)], BLUE, 5, "2 9"))               # Trafaria-Alges trial
    # bridge label along the Fertagus crossing
    s.append(text(318, 600, "Ponte 25 de Abril", 16, bold=False, anchor="middle", fill=WINE))
    # stations: hub ring = interchange, plain dot otherwise
    # hub ring centre filled with Metro line colour where applicable
    hubs = [(370,380,"#0075BE"),(460,345,"#E8A000"),(545,370,"#00A651"),
            (640,300,"#E30613"),(625,475,"#0075BE"),(470,470,"#00A651"),
            (430,545,"#00A651"),(575,545,"#0075BE"),(340,705,None),
            (540,830,None),(560,690,None),(430,645,None)]
    dots = [(80,235),(175,275),(250,320),(605,335),(675,215),(700,140),
            (720,70),(365,465),(60,560),(150,575),(235,560),(320,550),
            (365,790),(450,818),(620,960),(520,762),(200,695),(290,705),
            (655,758),(765,630)]
    s += [dot(x, y, 7) for x, y in dots]
    for x, y, c in hubs:
        s.append(f'<circle cx="{x}" cy="{y}" r="11" fill="#FFFFFF" stroke="#1A4478" stroke-width="4"/>')
        if c:
            s.append(f'<circle cx="{x}" cy="{y}" r="5" fill="{c}"/>')
    labels = [
        (72,228,"Sintra","end",21), (185,308,"Mira-Sintra-Meleças","middle",20),
        (145,150,"Linha do Oeste ↑","middle",18), (250,352,"Cacém","middle",21),
        (370,348,"Sete Rios","middle",20), (465,318,"Entrecampos","middle",20),
        (560,345,"Roma-Areeiro","middle",20), (655,305,"Oriente","start",21),
        (660,220,"Alverca","end",21), (685,145,"Vila Franca","end",21),
        (705,75,"Azambuja","end",21),
        (485,477,"Rossio","start",21), (350,472,"Campolide","end",19),
        (75,533,"Cascais","middle",21), (150,608,"Oeiras","middle",21),
        (235,533,"Algés","middle",21), (320,523,"Belém","middle",21),
        (430,520,"Cais do Sodré","middle",20),
        (640,482,"Santa Apolónia","start",19),
        (590,540,"Terreiro do Paço","start",19),
        (445,652,"Cacilhas","start",21), (320,688,"Pragal","end",21),
        (380,797,"Corroios","start",21), (575,697,"Barreiro","start",21),
        (555,837,"Pinhal Novo","start",21), (620,995,"Setúbal","middle",21),
        (172,725,"Trafaria","middle",20), (295,750,"Porto Brandão","middle",20),
        (655,790,"Seixal","middle",20), (782,662,"Montijo","end",20),
    ]
    s += [text(x, y, t, size, anchor=a) for x, y, t, a, size in labels]
    # MTS badges (own map) at Cacilhas + Pragal
    for x, y in [(445,662)]:
        s.append(f'<rect x="{x}" y="{y}" width="52" height="26" rx="13" fill="#0C807E"/>')
        s.append(text(x+26, y+18, "MTS", 15, anchor="middle", fill="#FFFFFF", halo=False))
    s.append(text(160, 515, "north bank", 15, bold=False, anchor="middle", fill=BLUE))
    s.append(text(95, 772, "south bank", 16, bold=False, anchor="middle", fill=BLUE))
    s += legend([(GREEN,"CP suburban",""),(WINE,"Fertagus",""),(BLUE,"Ferry · Algés trial","2 9")], y=1048)
    s.append(text(36, 1082, "Ring = interchange (centre = Metro line) · thick = Sintra+Azambuja · MTS map → own page.",
                  16, bold=False, halo=False))
    save("lisbon-suburban-map.svg", s)


# ---------------------------------------------------------------- CP Porto
def porto():
    s = head("CP Porto suburban",
             "São Bento / Campanhã trunk", 760, 1100)
    s.append(f'<polygon fill="{WATER}" points="0,600 760,575 760,635 0,660"/>')
    s.append(text(60, 632, "Rio Douro", 19, bold=False, fill=BLUE))
    s.append(line([(220,555),(360,540),(430,430),(430,300),(470,220),(450,150),(430,85)], GREEN))  # Braga
    s.append(line([(470,220),(560,265),(640,185)], GREEN))                                          # Guimarães
    s.append(line([(430,430),(500,400),(570,370),(675,340)], GREEN))                                # Marco
    s.append(line([(110,430),(280,480),(360,540)], GREEN, 6, "10 8"))                               # Leixões
    s.append(line([(360,540),(330,655),(300,765),(290,855),(280,945)], GREEN))                      # Aveiro
    stations = [(220,555),(360,540),(430,430),(430,300),(470,220),(450,150),(430,85),
                (560,265),(640,185),(500,400),(570,370),(675,340),(110,430),(280,480),
                (330,655),(300,765),(290,855),(280,945)]
    s += [dot(x, y) for x, y in stations]
    labels = [
        (220,528,"São Bento","middle"), (375,532,"Campanhã","start"),
        (417,458,"Ermesinde","end"), (417,293,"Trofa","end"),
        (485,215,"Lousado","start"), (437,145,"Nine","end"),
        (445,80,"Braga","start"), (575,300,"Santo Tirso","middle"),
        (640,160,"Guimarães","middle"), (500,372,"Valongo","middle"),
        (570,342,"Penafiel","middle"), (745,402,"Marco de Canaveses","end"),
        (110,402,"Leça do Balio","middle"), (255,442,"Contumil","middle"),
        (345,662,"Vila Nova de Gaia","start"), (285,772,"Espinho","end"),
        (275,862,"Ovar","end"), (280,982,"Aveiro","middle"),
    ]
    s += [text(x, y, t, 21, anchor=a) for x, y, t, a in labels]
    # metro badges clear of the Douro band
    s.append('<rect x="150" y="565" width="110" height="30" rx="15" fill="#E8A000"/>')
    s.append(text(205, 587, "Metro D", 17, anchor="middle", fill="#1A1A1A", halo=False))
    s.append('<rect x="400" y="552" width="170" height="30" rx="15" fill="#1A4478"/>')
    s.append(text(485, 574, "Metro A B C E F", 17, anchor="middle", fill="#FFFFFF", halo=False))
    s.append('<rect x="318" y="742" width="76" height="28" rx="14" fill="#007A33"/>')
    s.append(text(356, 762, "Vouga", 16, anchor="middle", fill="#FFFFFF", halo=False))
    s.append(text(36, 1055, "Marco line continues as the Douro line to Régua / Pocinho (Regional).", 17, bold=False, halo=False))
    s.append(text(36, 1083, "Andante boundary: see cross-over table — beyond it, CP ticket or Passe Verde.", 17, bold=False, halo=False))
    # legend above notes would collide; put at top-right empty space
    s += legend([(GREEN,"CP urban",""),(GREEN,"Leixões (limited)","10 8")], x=36, y=1020)
    save("cp-porto-map.svg", s)

# ---------------------------------------------------------------- interurban
def interurban():
    s = head("Interurban buses", "Main corridors — Lisboa and Porto hubs", 640, 1000)
    s.append(f'<polygon fill="#F2F6FA" stroke="#B9CBDD" stroke-width="2" points="'
             '170,115 300,105 470,105 560,85 545,220 500,330 520,520 470,760 440,905 '
             '250,920 180,900 150,700 120,640 165,520 190,340 175,200 170,90"/>')
    C = {"Braga":(255,125),"Porto":(225,195),"Vila Real":(365,185),"Bragança":(545,95),
         "Aveiro":(235,305),"Viseu":(365,285),"Guarda":(485,305),"Coimbra":(305,385),
         "Leiria":(215,475),"Santarém":(275,545),"Lisboa":(185,645),
         "Castelo Branco":(455,455),"Évora":(385,645),"Beja":(405,745),
         "Faro":(425,885),"Lagos":(265,885)}
    routes = [("Porto","Braga"),("Porto","Vila Real"),("Vila Real","Bragança"),
              ("Porto","Aveiro"),("Aveiro","Coimbra"),("Coimbra","Viseu"),
              ("Viseu","Guarda"),("Lisboa","Santarém"),("Santarém","Coimbra"),
              ("Lisboa","Leiria"),("Lisboa","Castelo Branco"),("Lisboa","Évora"),
              ("Évora","Beja"),("Beja","Faro"),("Lisboa","Faro"),("Lagos","Faro")]
    for a, b in routes:
        s.append(line([C[a], C[b]], RED, 5))
    s += [dot(x, y, 7) for x, y in C.values()]
    labels = [("Braga",14,-6,"start"),("Porto",-14,6,"end"),("Vila Real",0,-16,"middle"),
              ("Bragança",0,-16,"middle"),("Aveiro",-14,6,"end"),("Viseu",0,-16,"middle"),
              ("Guarda",14,6,"start"),("Coimbra",14,6,"start"),("Leiria",-14,6,"end"),
              ("Santarém",16,6,"start"),("Lisboa",-14,2,"end"),
              ("Castelo Branco",14,6,"start"),("Évora",14,6,"start"),
              ("Beja",14,6,"start"),("Faro",0,34,"middle"),("Lagos",0,34,"middle")]
    for name, dx, dy, a in labels:
        x, y = C[name]
        s.append(text(x + dx, y + dy, name, 20, anchor=a))
    s.append(text(171, 672, "Oriente/Sete Rios", 16, bold=False, anchor="end"))
    s.append(text(211, 222, "Campanhã", 16, bold=False, anchor="end"))
    s += legend([(RED,"Main interurban corridors","")], x=300, y=965)
    save("interurban-map.svg", s)

if __name__ == "__main__":
    import sys
    todo = sys.argv[1:] or ["lisbon", "porto", "interurban"]
    for name in todo:
        globals()[name]()
