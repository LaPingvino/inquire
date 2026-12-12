# 101 — CP Lisboa map redesign (2026-12-12)

Joop: "CP Lisboa is not amazing... Last bus one is acceptable.
CP Porto much better", plus: use Fertagus official maps and TTSL
ferry diagrams as structure/layout reference, adapted to pocket
schematic, not copied artwork. Bus + CP Porto maps untouched.

Structure borrowed: Fertagus official = one spine, short Cintura
segment in Lisbon, bridge as explicit labelled crossing, evenly
spaced south stations, intermodal badges. TTSL = ferry routes
fanning between two aligned banks over a stylised estuary.

Real errors in the previous hand map, fixed: Cascais line drawn
into Santa Apolónia (terminus Cais do Sodré); Fertagus station
order Roma-Areeiro→Entrecampos→Sete Rios→Campolide→bridge→Pragal;
Oeste branch detached from Mira-Sintra-Meleças; Seixal + Montijo
ferries missing entirely. Now: parallel offset lines on shared
corridors (Sintra/Fertagus Cintura, Fertagus/Sado Pinhal
Novo–Setúbal), thick Sintra+Azambuja trunk, hub rings with
Metro-line colour centre, Ponte 25 de Abril labelled, estuary
with Mar da Palha / Baía do Seixal / Barreiro peninsula, ferry
loop both coasts uncramped.

InqWire spec (lisbon-suburban-inqwire.toml alongside) completed
with Seixal/Montijo ferries; `inqwire check` exit 0, warnings
only. Feedback: adding two ferry stations shifted the label
solver enough that the previously-passing
`area:Barreiro peninsula` assertion failed (name mostly on
water) until the feature point moved south — area-feature label
placement is fragile under unrelated additions; a check that
names *why* (which labels/edges displaced it) would help.
Centre warnings remain the known dense-core set
(label_far Entrecampos, edge_through_label Cais/Terreiro,
label_gap Belém/Belém pier, water_over_label infos) — the hand
schematic still reads better at pocket size; assertions remain
exactly right and caught the spec/map drift (missing ferries).

Guide: EN 50pp, PT 52pp, ES 51pp, KDP interior 49pp.
Tests: 40 OK (2 new CpLisboaRedesign: Cascais terminus,
Fertagus order, ferry fan, hub rings, anchored labels).
