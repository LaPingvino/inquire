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
    s = head("Suburban trains + ferries",
             "Schematic — centre expanded, key stations only", 760, 1020)
    # Tagus: Mar da Palha east, south shore band, Baía do Seixal notch
    s.append(f'<polygon fill="{WATER}" points="560,120 760,80 760,700 700,700 660,620 '
             f'560,640 500,600 470,660 430,620 380,640 300,660 120,680 40,660 '
             f'40,560 180,540 300,530 430,520 520,500 560,420 540,300 560,120"/>')
    s.append(text(685, 475, "Mar da Palha", 19, bold=False, anchor="middle", fill=BLUE))
    s.append(text(655, 250, "Rio Tejo", 19, bold=False, anchor="middle", fill=BLUE))
    s.append(text(520, 718, "Baía do Seixal", 17, bold=False, anchor="middle", fill=BLUE))
    # lines
    s.append(line([(90,300),(150,335),(340,335),(520,335),(565,245),(595,180),(665,95)], GREEN))          # Sintra->Alverca/Azambuja
    s.append(line([(520,335),(565,245)], GREEN, 11))                                                       # shared Sintra+Azambuja
    s.append(line([(185,315),(215,215)], GREEN, 5))                                                        # Oeste branch
    s.append(line([(340,335),(365,430)], GREEN))                                                           # Rossio branch
    s.append(line([(70,520),(150,500),(230,485),(300,475),(385,475),(500,455)], GREEN))                    # Cascais line
    s.append(line([(455,360),(410,385),(340,335),(320,410),(335,590),(385,665),(620,645),(645,805)], WINE))# Fertagus
    s.append(line([(545,615),(620,645)], GREEN))                                                           # Sado Barreiro-Pinhal
    # ferries (dotted blue)
    s.append(line([(475,505),(545,615)], BLUE, 5, "2 9"))                                                  # Terreiro-Barreiro
    s.append(line([(385,475),(435,565)], BLUE, 5, "2 9"))                                                  # Cais-Cacilhas
    s.append(line([(300,475),(265,615)], BLUE, 5, "2 9"))                                                  # Belém-Porto Brandão
    s.append(line([(265,615),(180,595)], BLUE, 5, "2 9"))                                                  # Porto Brandão-Trafaria
    s.append(line([(180,595),(230,485)], BLUE, 5, "2 9"))                                                  # Trafaria-Algés trial
    stations = [(90,300),(150,335),(340,335),(520,335),(565,245),(595,180),(665,95),
                (365,430),(70,520),(150,500),(230,485),(300,475),(385,475),(500,455),
                (475,505),(455,360),(410,385),(335,590),(385,665),(620,645),(645,805),
                (545,615),(435,565),(265,615),(180,595)]
    s += [dot(x, y) for x, y in stations]
    labels = [
        (78,282,"Sintra","end"), (150,368,"Cacém","middle"),
        (228,205,"Linha do Oeste ↑","start"), (265,270,"Mira-Sintra-Meleças","middle"),
        (325,312,"Sete Rios","middle"), (505,312,"Oriente","middle"),
        (552,238,"Alverca","end"), (582,173,"Vila Franca","end"),
        (652,82,"Azambuja","end"), (578,300,"Sintra+Azambuja","start"),
        (385,418,"Rossio","start"),
        (70,492,"Cascais","middle"), (150,532,"Oeiras","middle"),
        (230,458,"Algés","middle"), (300,508,"Belém","middle"),
        (400,448,"Cais do Sodré","middle"), (512,440,"Santa Apolónia","start"),
        (488,512,"Terreiro do Paço","start"),
        (468,385,"Roma-Areeiro","start"), (380,392,"Entrecampos","end"),
        (322,585,"Pragal","end"), (385,700,"Corroios","middle"),
        (620,682,"Pinhal Novo","middle"), (645,842,"Setúbal","middle"),
        (560,610,"Barreiro","start"), (448,572,"Cacilhas","start"),
        (280,655,"Porto Brandão","middle"), (150,630,"Trafaria","middle"),
    ]
    s += [text(x, y, t, 21, anchor=a) for x, y, t, a in labels]
    s.append(text(435, 602, "ferry · MTS map →", 16, bold=False, anchor="middle"))
    s.append(text(120, 462, "north bank", 16, bold=False, fill=BLUE))
    s.append(text(90, 712, "south bank", 16, bold=False, fill=BLUE))
    s += legend([(GREEN,"CP suburban",""),(WINE,"Fertagus",""),(BLUE,"Ferry · Algés trial","2 9")], y=965)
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
    lisbon(); porto(); interurban()
