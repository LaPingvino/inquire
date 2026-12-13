#!/usr/bin/env python3
"""Porto Andante zones, geographic (Joop 13 Dec 2026 redo):
- main map: zone GROUPS (all numbered zones of a municipality
  together, e.g. PRT1-3) on real municipality polygons (OSM, ODbL);
  fill = ticket needed from central Porto PRT1 (range where the
  group spans rings); grey = bus-only groups, count in the app.
- direct connections only (metro lines A-F): each drawn connection
  is labelled with its Z number = zones travelled end to end.
  Direct connection != shared border.
- mini subdivision maps: how each group splits into numbered
  zones (sectors approximate, not official boundaries).
Zone codes / Z values from guide matrix (andante.pt-derived)."""
import pathlib
from geo_polygons import parts, centroid, projector, text, polygon_el
ROOT = pathlib.Path(__file__).parent
NAVY, GREY = "#1A4478", "#555555"
# Z2..Z6 fills (from PRT1)
ZFILL = {2:"#F6C177", 3:"#F2A65A", 4:"#E07A5F", 5:"#C65D7B", 6:"#9B5DE5"}
# name, group label, zmin, zmax (None = bus-only group)
GROUPS = [
 ("Póvoa","PV_VC Póvoa",6,6),("V. do Conde","VCD3/8 V. do Conde",4,5),
 ("Trofa","Trofa",None,None),("S. Tirso","S. Tirso",None,None),
 ("Maia","MAI1/2/4 Maia",3,4),("Matosinhos","MTS1 Matosinhos",3,3),
 ("Porto","PRT1-3 Porto",2,2),("Valongo","Valongo",None,None),
 ("Gondomar","GDM1 Gondomar",3,3),("Gaia","VNG1/2 Gaia",2,3),
 ("Paredes","Paredes",None,None)]
# direct metro connections: line, colour, corridor lon/lat, Z labels (lon,lat,text)
LINES = [
 ("A","#3D85C6",[(-8.615,41.152),(-8.66,41.165),(-8.69,41.18),(-8.715,41.185)],
  [(-8.70,41.168,"A · Z3")]),
 ("B","#C61D23",[(-8.60,41.16),(-8.63,41.19),(-8.66,41.235),(-8.70,41.30),(-8.735,41.36),(-8.76,41.38)],
  [(-8.685,41.245,"B · Z4 airport"),(-8.72,41.325,"Z5"),(-8.75,41.375,"Z6 Póvoa")]),
 ("C","#00A651",[(-8.615,41.152),(-8.635,41.19),(-8.625,41.225),(-8.615,41.26)],
  [(-8.60,41.215,"C · Z3 Maia"),(-8.65,41.262,"Z4 ISMAI")]),
 ("D","#E8A000",[(-8.615,41.155),(-8.61,41.14),(-8.605,41.125),(-8.59,41.10)],
  [(-8.63,41.13,"D · Z2 Gaia"),(-8.575,41.095,"Z3")]),
 ("E","#7B2CBF",[(-8.615,41.152),(-8.65,41.20),(-8.675,41.235)],
  [(-8.625,41.205,"E · Z4")]),
 ("F","#F4841A",[(-8.60,41.16),(-8.56,41.165),(-8.52,41.175),(-8.50,41.19)],
  [(-8.545,41.155,"F · Z3 Fânzeres")]),
]
# mini subdivision panels: title, municipalities, sectors
# sector = (code, zfill, polygon lon/lat, label lon/lat)
PANELS = [
 ("Porto PRT", ["Porto"], [
   ("PRT2",2,[(-8.70,41.19),(-8.645,41.19),(-8.64,41.16),(-8.67,41.15),(-8.70,41.155)],(-8.67,41.17)),
   ("PRT3",2,[(-8.645,41.19),(-8.565,41.19),(-8.56,41.16),(-8.60,41.155),(-8.64,41.16)],(-8.60,41.175)),
   ("PRT1",2,[(-8.70,41.155),(-8.67,41.15),(-8.64,41.16),(-8.60,41.155),(-8.56,41.16),(-8.56,41.13),(-8.70,41.13)],(-8.615,41.145))]),
 ("Gaia VNG", ["Gaia"], [
   ("VNG1",2,[(-8.68,41.145),(-8.50,41.145),(-8.52,41.10),(-8.68,41.10)],(-8.60,41.125)),
   ("VNG2",3,[(-8.60,41.10),(-8.52,41.10),(-8.50,41.03),(-8.62,41.03)],(-8.565,41.07))]),
 ("Matosinhos/Maia", ["Matosinhos","Maia"], [
   ("MTS1",3,[(-8.73,41.20),(-8.685,41.20),(-8.68,41.16),(-8.73,41.16)],(-8.705,41.18)),
   ("PRT2",2,[(-8.685,41.20),(-8.65,41.20),(-8.645,41.16),(-8.68,41.16)],(-8.665,41.18)),
   ("MAI1",3,[(-8.65,41.225),(-8.58,41.225),(-8.575,41.16),(-8.645,41.16),(-8.65,41.20)],(-8.61,41.19)),
   ("MAI2",4,[(-8.68,41.27),(-8.58,41.27),(-8.58,41.225),(-8.65,41.225),(-8.68,41.24)],(-8.625,41.25)),
   ("MAI4",3,[(-8.58,41.27),(-8.53,41.24),(-8.54,41.16),(-8.575,41.16),(-8.58,41.225)],(-8.555,41.20))]),
 ("North coast", ["Póvoa","V. do Conde"], [
   ("PV_VC",6,[(-8.80,41.42),(-8.68,41.42),(-8.69,41.34),(-8.79,41.34)],(-8.74,41.38)),
   ("VCD3",5,[(-8.79,41.34),(-8.69,41.34),(-8.68,41.27),(-8.76,41.27)],(-8.725,41.305)),
   ("VCD8",4,[(-8.76,41.27),(-8.68,41.27),(-8.66,41.225),(-8.72,41.225)],(-8.695,41.245))]),
 ("East", ["Gondomar","Valongo"], [
   ("GDM1",3,[(-8.58,41.20),(-8.48,41.20),(-8.47,41.13),(-8.58,41.13)],(-8.525,41.165)),
   ("MAI4",3,[(-8.58,41.24),(-8.50,41.24),(-8.50,41.20),(-8.58,41.20)],(-8.54,41.22))]),
]

def main():
    W, top = 640, 96
    names = [g[0] for g in GROUPS]
    allpts = [p for n in names for _, r in parts(n, tol=0.002) for p in r]
    # crop to core: drop far south/east tails by bbox clamp in projector input
    proj, mh = projector([(max(-8.86,min(-8.34,x)), max(41.02,min(41.43,y))) for x,y in allpts], W, top)
    # NOTE projector bbox from clamped pts; proj itself unclamped
    H = top + mh + 330
    s = [f'<svg xmlns="http://www.w3.org/2000/svg" width="620" height="{round(620*H/W)}" viewBox="0 0 {W} {H:.0f}">',
         '<rect width="100%" height="100%" fill="#FFFFFF"/>',
         text(36,46,"Porto Andante zones — groups",30,fill=NAVY,anchor="start"),
         text(36,74,"Fill = ticket from centre (PRT1) · lines = direct metro, labelled Z end-to-end",15,False,GREY,"start")]
    s.append(f'<clipPath id="mainclip"><rect x="0" y="{top}" width="{W}" height="{mh:.0f}"/></clipPath>')
    s.append('<g clip-path="url(#mainclip)">')
    labels = []
    for name, glabel, zmin, zmax in GROUPS:
        colour = ZFILL[zmin] if zmin else "#D9D9D9"
        for _, ring in parts(name, tol=0.002):
            s.append(polygon_el(ring, proj, colour, 0.55 if zmin else 0.5, 1.8))
        cx, cy = proj(centroid(parts(name, tol=0.002)[0][1]))
        cx, cy = cx + {"Matosinhos":-26,"Maia":34,"Porto":6,"Gaia":-30,"Espinho":30}.get(name,0), cy + {"Matosinhos":26,"Maia":-54,"Porto":-16}.get(name,0)
        ztxt = f"Z{zmin}" + (f"–Z{zmax}" if zmax and zmax != zmin else "") if zmin else "bus zones"
        labels.append(text(cx, cy, glabel, 13))
        labels.append(text(cx, cy+16, ztxt, 12, False, GREY))
    # Douro band
    pts = " ".join(f"{x:.0f},{y:.0f}" for x,y in (proj(p) for p in
          [(-8.67,41.145),(-8.60,41.14),(-8.52,41.145),(-8.46,41.152)]))
    s.append(f'<polyline points="{pts}" fill="none" stroke="#A9CFE8" stroke-width="10" stroke-opacity="0.8" stroke-linecap="round"/>')
    for line, colour, corridor, zlabels in LINES:
        pts = " ".join(f"{x:.0f},{y:.0f}" for x,y in (proj(p) for p in corridor))
        s.append(f'<polyline points="{pts}" fill="none" stroke="{colour}" stroke-width="4.5" stroke-linejoin="round" stroke-linecap="round"/>')
        for lon, lat, lab in zlabels:
            x, y = proj((lon, lat))
            s.append(f'<rect x="{x-34:.0f}" y="{y-12:.0f}" width="68" height="20" rx="9" fill="#FFFFFF" stroke="{colour}" stroke-width="2"/>')
            s.append(text(x, y+3, lab, 12))
    s.append('</g>'); s += labels
    # legend
    ly = top + mh + 26; lx = 36
    for z in (2,3,4,5,6):
        s.append(f'<rect x="{lx}" y="{ly}" width="24" height="17" fill="{ZFILL[z]}" fill-opacity="0.6" stroke="{ZFILL[z]}" stroke-width="2"/>')
        s.append(text(lx+29, ly+14, f"Z{z} from PRT1", 13, False, anchor="start")); lx += 118
    # mini panels
    py = ly + 44; pw = (W-72)/3; ph = 190
    s.append(text(36, py-8, "How each group subdivides (sectors approximate)", 16, fill=NAVY, anchor="start"))
    for i, (title, munis, sectors) in enumerate(PANELS):
        ox, oy = 36 + (i % 3)*pw, py + (i//3)*(ph+8)
        pts_all = [p for n in munis for _, r in parts(n, tol=0.002) for p in r]
        # local projector into panel box
        minx = min(p[0] for p in pts_all); maxx = max(p[0] for p in pts_all)
        miny = min(p[1] for p in pts_all); maxy = max(p[1] for p in pts_all)
        import math
        kx = math.cos(math.radians((miny+maxy)/2))
        sc = min((pw-16)/((maxx-minx)*kx), (ph-42)/(maxy-miny))
        def lp(p, ox=ox, oy=oy, minx=minx, maxy=maxy, kx=kx, sc=sc):
            return (ox+8+(p[0]-minx)*kx*sc, oy+30+(maxy-p[1])*sc)
        s.append(f'<rect x="{ox:.0f}" y="{oy:.0f}" width="{pw-8:.0f}" height="{ph}" fill="#FAFAFA" stroke="#CCCCCC"/>')
        s.append(text(ox+10, oy+20, title, 14, fill=NAVY, anchor="start"))
        clip = f'clip{i}'
        s.append(f'<clipPath id="{clip}">')
        for n in munis:
            for _, ring in parts(n, tol=0.002):
                pp = " ".join(f"{x:.1f},{y:.1f}" for x,y in (lp(p) for p in ring))
                s.append(f'<polygon points="{pp}"/>')
        s.append('</clipPath>')
        s.append(f'<g clip-path="url(#{clip})">')
        for code, z, poly, _ in sectors:
            pp = " ".join(f"{x:.1f},{y:.1f}" for x,y in (lp(p) for p in poly))
            s.append(f'<polygon points="{pp}" fill="{ZFILL[z]}" fill-opacity="0.55" stroke="#FFFFFF" stroke-width="2.5"/>')
        s.append('</g>')
        for n in munis:
            for _, ring in parts(n, tol=0.002):
                s.append(polygon_el(ring, lp, "#888888", 0.0, 1.6))
        for code, z, poly, lab in sectors:
            x, y = lp(lab); s.append(text(x, y, code, 13))
    fy = py + 2*(ph+8) + 18
    s.append(text(36, fy, "Z = zones travelled on that direct connection. Boundaries © OpenStreetMap (ODbL), simplified; sectors approximate — machine/app count authoritative.", 11, False, GREY, "start"))
    s.append('</svg>')
    (ROOT/"porto-zones-map.svg").write_text(''.join(s)); print("wrote porto-zones-map.svg", round(H))

if __name__ == "__main__":
    main()
