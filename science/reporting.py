import base64
import io
import json
import os
import matplotlib
matplotlib.use("Agg")
import matplotlib.pyplot as plt
import numpy as np
import pandas as pd

HERE = os.path.dirname(os.path.abspath(__file__))
DATA, OUT = os.path.join(HERE, "data"), os.path.join(HERE, "output")
VERT, FORET, MENTHE = "#1F7A4D", "#123B28", "#8CC084"
PAL = ["#1F7A4D", "#E0A030", "#2F7FB5", "#C45A5A", "#7B5EA7", "#5AA9A0"]
plt.rcParams.update({"font.size": 9, "axes.spines.top": False, "axes.spines.right": False,
                     "axes.titleweight": "bold", "axes.titlesize": 10.5, "axes.prop_cycle": plt.cycler(color=PAL)})
LIBELLES = {"particulier": "Particuliers", "artisan": "Artisans", "entreprise": "Entreprises",
            "association": "Associations", "formation": "Formations", "atelier": "Ateliers",
            "evenement": "Événements", "service": "Services"}
lib = lambda x: LIBELLES.get(x, x)


def img(fig):
    b = io.BytesIO()
    fig.savefig(b, format="png", dpi=130, bbox_inches="tight")
    plt.close(fig)
    return '<img src="data:image/png;base64,%s">' % base64.b64encode(b.getvalue()).decode()


def fig_grid(n, cols=2, h=3.4, w=5.2):
    rows = (n + cols - 1) // cols
    f, ax = plt.subplots(rows, cols, figsize=(w * cols, h * rows))
    ax = np.atleast_1d(ax).ravel()
    for a in ax[n:]:
        a.axis("off")
    return f, ax


def bar_labels(ax, fmt="%d", **kw):
    for c in ax.containers:
        if not hasattr(c, 'patches'):
            continue
        ax.bar_label(c, fmt=fmt, fontsize=8, padding=2, **kw)


def graphiques_acteurs(a):
    out = []
    types = [t for t in LIBELLES if t in a.type_acteur.unique()]
    f, ax = fig_grid(2)
    c = a.type_acteur.value_counts().reindex(types)
    ax[0].pie(c, labels=[lib(t) for t in c.index], autopct="%1.0f%%", startangle=90, colors=PAL, wedgeprops={"width": .55, "edgecolor": "w"})
    ax[0].set_title("Répartition des acteurs par type")
    v = a.ville.value_counts()
    ax[1].barh(v.index[::-1], v.values[::-1], color=VERT)
    ax[1].set_title("Acteurs par ville"); bar_labels(ax[1])
    out.append(("Qui sont nos acteurs ?", img(f)))
    f, ax = fig_grid(2)
    for i, t in enumerate(types):
        ax[0].hist(a[a.type_acteur == t].age, bins=range(15, 80, 5), alpha=.6, label=lib(t), color=PAL[i])
    ax[0].set_title("Distribution des âges"); ax[0].set_xlabel("âge"); ax[0].legend(fontsize=7)
    ax[1].boxplot([a[a.type_acteur == t].anciennete_mois for t in types], tick_labels=[lib(t) for t in types], patch_artist=True,
                  boxprops=dict(facecolor=MENTHE), medianprops=dict(color=FORET))
    ax[1].set_title("Ancienneté sur la plateforme (mois)")
    out.append(("Âge et ancienneté", img(f)))
    f, ax = fig_grid(2)
    m = a.groupby("type_acteur")[["nb_annonces", "nb_depots", "nb_projets"]].mean().reindex(types)
    m.rename(columns={"nb_annonces": "annonces", "nb_depots": "dépôts", "nb_projets": "projets"}).set_axis([lib(t) for t in m.index]).plot.bar(ax=ax[0], rot=0, width=.8)
    ax[0].set_title("Activité moyenne par acteur"); ax[0].legend(fontsize=7)
    ax[1].boxplot([a[a.type_acteur == t].score_upcycling for t in types], tick_labels=[lib(t) for t in types], patch_artist=True,
                  boxprops=dict(facecolor=MENTHE), medianprops=dict(color=FORET))
    ax[1].set_title("Upcycling Score")
    out.append(("Activité et Upcycling Score", img(f)))
    f, ax = fig_grid(2)
    mt = pd.crosstab(a.type_acteur, a.materiau_pref, normalize="index").reindex(types) * 100
    mt.set_axis([lib(t) for t in mt.index]).plot.bar(stacked=True, ax=ax[0], rot=0, colormap="Greens")
    ax[0].set_title("Matériau préféré (%)"); ax[0].legend(fontsize=7, ncol=3)
    cn = pd.crosstab(a.type_acteur, a.canal_acquisition).reindex(types)
    cn.set_axis([lib(t) for t in cn.index]).plot.bar(stacked=True, ax=ax[1], rot=0, color=PAL)
    ax[1].set_title("Canal d'acquisition"); ax[1].legend(fontsize=7)
    out.append(("Matériaux et acquisition", img(f)))
    f, ax = fig_grid(2)
    ax[0].bar([lib(t) for t in types], [a[a.type_acteur == t].budget_mensuel.median() for t in types], color=VERT)
    ax[0].set_title("Budget mensuel médian (€)"); bar_labels(ax[0])
    ct = pd.crosstab(a.type_acteur, a.prestation_demandee).reindex(types)[["formation", "atelier", "evenement", "service"]]
    ct = ct.div(ct.sum(axis=1), axis=0) * 100
    im = ax[1].imshow(ct.values, cmap="Greens", aspect="auto")
    ax[1].set_xticks(range(4), [lib(c) for c in ct.columns]); ax[1].set_yticks(range(len(types)), [lib(t) for t in types])
    for i in range(len(types)):
        for j in range(4):
            ax[1].text(j, i, "%d%%" % ct.values[i, j], ha="center", va="center", fontsize=9, color="#fff" if ct.values[i, j] > 45 else "#111")
    ax[1].set_title("Prestation demandée selon le type d'acteur"); ax[1].spines[:].set_visible(False)
    out.append(("Budget et besoins", img(f)))
    return out


def stats_prestations(p, ins):
    ok = ins[ins.statut != "annulee"]
    s = ins.groupby("prestation_id").agg(inscriptions=("id", "size"), annulations=("statut", lambda x: (x == "annulee").sum()),
                                         reins=("reinscription", "sum"), note=("note", "mean"))
    s["confirmees"] = ok.groupby("prestation_id").size()
    s = p.set_index("id").join(s).fillna(0)
    s["capacite"] = s.places * s.sessions
    s["remplissage"] = s.confirmees / s.capacite * 100
    s["taux_reins"] = s.reins / s.inscriptions * 100
    s["taux_annul"] = s.annulations / s.inscriptions * 100
    s["ca"] = ok.assign(prix=ok.prix).groupby("prestation_id").prix.sum().reindex(s.index).fillna(0)
    return s


def graphiques_prestations(p, ins, s):
    out = []
    ins = ins.copy(); ins["mois"] = pd.to_datetime(ins.date_inscription).dt.to_period("M").astype(str)
    short = lambda t: t if len(t) < 34 else t[:32] + "…"
    f, ax = plt.subplots(figsize=(11, 7))
    t = s.sort_values("inscriptions")
    ax.barh([short(x) for x in t.titre], t.inscriptions, color=[PAL[["formation", "atelier", "evenement", "service"].index(k)] for k in t.type])
    ax.set_title("Inscriptions par prestation (couleur = type)"); bar_labels(ax)
    from matplotlib.patches import Patch
    ax.legend(handles=[Patch(color=PAL[i], label=lib(k)) for i, k in enumerate(["formation", "atelier", "evenement", "service"])], loc="lower right")
    out.append(("Succès : nombre d'inscriptions par prestation", img(f)))
    f, ax = fig_grid(2, h=5.6)
    t = s.sort_values("remplissage")
    ax[0].barh([short(x) for x in t.titre], t.remplissage, color=VERT); ax[0].axvline(100, color="#999", ls="--", lw=.8)
    ax[0].set_title("Taux de remplissage (%)"); ax[0].tick_params(axis="y", labelsize=7)
    t = s.sort_values("taux_reins")
    ax[1].barh([short(x) for x in t.titre], t.taux_reins, color="#E0A030")
    ax[1].set_title("Taux de réinscription (%)"); ax[1].tick_params(axis="y", labelsize=7)
    out.append(("Remplissage et réinscriptions", img(f)))
    g = s.groupby("type").agg(insc=("inscriptions", "sum"), reins=("reins", "sum"), ann=("annulations", "sum"), note=("note", "mean"),
                              ca=("ca", "sum"), conf=("confirmees", "sum"), cap=("capacite", "sum")).reindex(["formation", "atelier", "evenement", "service"])
    f, ax = fig_grid(4, h=3.0, w=3.9)
    cols = [PAL[i] for i in range(4)]
    for a_, (col, titre, fmt) in zip(ax, [(g.insc, "Inscriptions", "%d"), (g.reins / g.insc * 100, "Réinscriptions (%)", "%.0f"),
                                          (g.note, "Note moyenne /5", "%.2f"), (g.ca, "Chiffre d'affaires (€)", "%d")]):
        a_.bar([lib(i) for i in g.index], col, color=cols); a_.set_title(titre); bar_labels(a_, fmt)
        a_.tick_params(axis="x", labelsize=8)
    f.subplots_adjust(hspace=.45)
    out.append(("Comparaison par type de prestation", img(f)))
    f, ax = fig_grid(2)
    m = ins.pivot_table(index="mois", columns="type", values="id", aggfunc="count").fillna(0)
    m.rename(columns=lib).plot(ax=ax[0], marker="o", ms=3); ax[0].set_title("Inscriptions par mois"); ax[0].tick_params(axis="x", rotation=60, labelsize=7)
    r = ins.groupby("mois").reinscription.mean() * 100
    ax[1].plot(r.index, r.values, marker="o", ms=3, color="#E0A030"); ax[1].set_title("Part de réinscriptions par mois (%)")
    ax[1].tick_params(axis="x", rotation=60, labelsize=7)
    out.append(("Évolution dans le temps", img(f)))
    f, ax = fig_grid(2)
    n = ins.note.dropna().astype(int).value_counts().sort_index()
    ax[0].bar(n.index.astype(str), n.values, color=VERT); ax[0].set_title("Notes de satisfaction"); bar_labels(ax[0])
    st = ins.statut.value_counts()
    ax[1].pie(st, labels=st.index, autopct="%1.0f%%", colors=[VERT, "#C45A5A", "#E0A030"], wedgeprops={"width": .55, "edgecolor": "w"})
    ax[1].set_title("Statut des inscriptions")
    out.append(("Satisfaction et annulations", img(f)))
    return out


def graphiques_modele(m):
    out = []
    cl = m["classes"]; cm = np.array(m["matrice_confusion"])
    f, ax = fig_grid(2, h=3.8)
    ax[0].imshow(cm, cmap="Greens")
    ax[0].set_xticks(range(len(cl)), [lib(c) for c in cl], rotation=30); ax[0].set_yticks(range(len(cl)), [lib(c) for c in cl])
    for i in range(len(cl)):
        for j in range(len(cl)):
            ax[0].text(j, i, cm[i, j], ha="center", va="center", color="#fff" if cm[i, j] > cm.max() / 2 else "#111")
    ax[0].set_xlabel("prédit"); ax[0].set_ylabel("réel"); ax[0].set_title("Matrice de confusion (jeu de test)")
    imp = m["importances"][:10][::-1]
    ax[1].barh([k for k, _ in imp], [v for _, v in imp], color=VERT); ax[1].set_title("Variables les plus utiles (permutation)")
    out.append(("Performances du modèle", img(f)))
    f, ax = plt.subplots(figsize=(6.5, 3))
    c = m["comparaison"]
    ax.bar(list(c), [v["cv_f1_macro"] for v in c.values()], yerr=[v["cv_std"] for v in c.values()], color=PAL[:3], capsize=4)
    ax.set_ylim(0, 1); ax.set_title("Comparaison des modèles (validation croisée, F1 macro)"); bar_labels(ax, "%.3f")
    out.append(("Choix du modèle", img(f)))
    return out


CSS = """*{box-sizing:border-box}body{font-family:'DM Sans','Segoe UI',system-ui,sans-serif;margin:0;background:#eef5e4;color:#18231C}
header{background:#123B28;color:#fff;padding:18px 28px}header h1{margin:0;font-size:1.5em}header p{margin:4px 0 0;opacity:.8}
nav{background:#1F7A4D;padding:8px 28px;position:sticky;top:0;z-index:5}nav a{color:#fff;margin-right:20px;text-decoration:none;font-weight:600}
main{max-width:1180px;margin:0 auto;padding:18px}section{margin-bottom:34px}h2{color:#123B28;border-bottom:3px solid #1F7A4D;padding-bottom:4px}
.kpis{display:grid;grid-template-columns:repeat(auto-fit,minmax(170px,1fr));gap:12px;margin:14px 0}
.kpi{background:#fff;border-radius:12px;padding:14px;text-align:center;border:1px solid #cfe3d5}.kpi b{display:block;font-size:1.8em;color:#1F7A4D}.kpi span{font-size:.85em;color:#56655B}
.card{background:#fff;border-radius:12px;padding:14px;margin:14px 0;border:1px solid #cfe3d5}.card h3{margin:0 0 8px;color:#1F7A4D}.card img{max-width:100%;height:auto}
table{border-collapse:collapse;width:100%;font-size:.88em}th,td{border-bottom:1px solid #dde8e0;padding:5px 8px;text-align:left}th{background:#e3efe6}
form.p{display:grid;grid-template-columns:repeat(auto-fit,minmax(170px,1fr));gap:10px}label{font-size:.82em;font-weight:600}input,select{width:100%;padding:7px;border:1px solid #b9cdbd;border-radius:7px;font:inherit}
button{background:#1F7A4D;color:#fff;border:0;border-radius:8px;padding:10px 18px;font-weight:700;cursor:pointer}#res{margin-top:12px;font-size:1.05em}
.bar{height:16px;background:#1F7A4D;border-radius:4px;display:inline-block;vertical-align:middle}.note{color:#56655B;font-size:.85em}"""


def tableau_prestations(s):
    r = ["<table><tr><th>Prestation</th><th>Type</th><th>Prix</th><th>Inscriptions</th><th>Remplissage</th><th>Réinscr.</th><th>Annul.</th><th>Note</th><th>CA</th></tr>"]
    for _, x in s.sort_values("inscriptions", ascending=False).iterrows():
        r.append("<tr><td>%s</td><td>%s</td><td>%d €</td><td>%d</td><td>%.0f %%</td><td>%.0f %%</td><td>%.0f %%</td><td>%.2f</td><td>%d €</td></tr>" % (
            x.titre, lib(x.type), x.prix, x.inscriptions, x.remplissage, x.taux_reins, x.taux_annul, x.note, x.ca))
    return "".join(r) + "</table>"


def formulaire(m):
    def sel(c): return "<label>%s<select name='%s'>%s</select></label>" % (c.replace("_", " "), c, "".join("<option>%s</option>" % o for o in m["categories"][c]))
    def num(c):
        lo, hi, med = m["plages"][c]; return "<label>%s<input type='number' name='%s' min='0' step='any' value='%d'></label>" % (c.replace("_", " "), c, med)
    cats = "".join(sel(c) for c in ["type_acteur", "ville", "materiau_pref", "canal_acquisition"])
    nums = "".join(num(c) for c in ["age", "anciennete_mois", "nb_annonces", "nb_depots", "nb_projets", "budget_mensuel", "visites_mois", "score_upcycling"])
    js = """<script>document.getElementById('fp').onsubmit=async e=>{e.preventDefault();const d=Object.fromEntries(new FormData(e.target));
    for(const k in d){if(!isNaN(d[k])&&d[k]!=='')d[k]=Number(d[k])}const r=document.getElementById('res');
    try{const x=await fetch('/api/predict',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(d)});const j=await x.json();
    if(!x.ok){r.textContent=j.error||'Erreur';return}
    const L={formation:'Formation',atelier:'Atelier',evenement:'Événement',service:'Service'};
    r.innerHTML='Prestation la plus probable : <b>'+L[j.prediction]+'</b><br>'+Object.entries(j.probabilites).sort((a,b)=>b[1]-a[1]).map(([k,v])=>L[k]+' <span class=bar style="width:'+Math.round(v*200)+'px"></span> '+(v*100).toFixed(0)+' %').join('<br>')}
    catch(_){r.textContent='Prédiction disponible uniquement quand le rapport est servi par le conteneur « science » (http://localhost:8002).'}}</script>"""
    return "<form class='p' id='fp'>%s%s<div style='align-self:end'><button>Prédire</button></div></form><div id='res' class='note'>Renseignez un profil puis cliquez sur « Prédire ».</div>%s" % (cats, nums, js)


def construire():
    a = pd.read_csv(os.path.join(DATA, "acteurs.csv"))
    p = pd.read_csv(os.path.join(DATA, "prestations.csv"))
    ins = pd.read_csv(os.path.join(DATA, "inscriptions.csv"))
    with open(os.path.join(OUT, "metrics.json"), encoding="utf-8") as f:
        m = json.load(f)
    s = stats_prestations(p, ins)
    ok = ins[ins.statut != "annulee"]
    kp = lambda v, l: "<div class='kpi'><b>%s</b><span>%s</span></div>" % (v, l)
    k1 = "".join([kp(len(a), "acteurs"), kp(a.type_acteur.nunique(), "types d'acteurs"), kp("%.0f" % a.age.mean(), "âge moyen"), kp("%.0f" % a.score_upcycling.mean(), "Upcycling Score moyen")])
    k2 = "".join([kp(len(ins), "inscriptions"), kp("%.0f %%" % (s.confirmees.sum() / s.capacite.sum() * 100), "remplissage global"),
                  kp("%.0f %%" % (ins.reinscription.mean() * 100), "réinscriptions"), kp("%.2f / 5" % ins.note.mean(), "satisfaction"), kp("%d €" % ok.prix.sum(), "chiffre d'affaires")])
    k3 = "".join([kp(m["modele"], "modèle retenu"), kp("%.0f %%" % (m["accuracy"] * 100), "précision (test)"), kp("%.2f" % m["f1_macro"], "F1 macro"), kp("%.0f %%" % (m["baseline_accuracy"] * 100), "référence naïve")])
    bloc = lambda L: "".join("<div class='card'><h3>%s</h3>%s</div>" % x for x in L)
    rap = m["rapport"]
    tr = "".join("<tr><td>%s</td><td>%.2f</td><td>%.2f</td><td>%.2f</td><td>%d</td></tr>" % (lib(c), rap[c]["precision"], rap[c]["recall"], rap[c]["f1-score"], rap[c]["support"]) for c in m["classes"])
    html = f"""<!doctype html><html lang="fr"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Reporting UpcycleConnect</title><style>{CSS}</style></head><body>
<header><h1>♻ UpcycleConnect — Reporting &amp; IA</h1><p>Bloc Sciences · Module 1 · données générées ({len(a)} acteurs, {len(ins)} inscriptions)</p></header>
<nav><a href="#acteurs">1. Acteurs</a><a href="#prestations">2. Prestations</a><a href="#ml">3. Modèle IA</a><a href="#predire">4. Prédire</a></nav><main>
<section id="acteurs"><h2>1. Description des acteurs</h2><div class="kpis">{k1}</div>{bloc(graphiques_acteurs(a))}</section>
<section id="prestations"><h2>2. Succès des prestations</h2><div class="kpis">{k2}</div>{bloc(graphiques_prestations(p, ins, s))}
<div class="card"><h3>Tableau de bord détaillé par prestation</h3>{tableau_prestations(s)}<p class="note">Réinscription : l'acteur avait déjà participé à une prestation du même type. Remplissage = inscriptions confirmées / (places × sessions).</p></div></section>
<section id="ml"><h2>3. Modèle de classification : quelle prestation un acteur va-t-il demander ?</h2><div class="kpis">{k3}</div>
<div class="card"><h3>Méthode</h3><p>Cible : <b>prestation_demandee</b> (formation, atelier, événement, service). {m['n_train']} acteurs pour l'entraînement, {m['n_test']} pour le test (découpage stratifié 80/20). Trois modèles comparés par validation croisée à 5 plis ; le meilleur est <b>{m['modele']}</b>. Variables : type d'acteur, ville, âge, ancienneté, activité (annonces, dépôts, projets), matériau préféré, budget, visites, canal d'acquisition, Upcycling Score.</p>
<table><tr><th>Classe</th><th>Précision</th><th>Rappel</th><th>F1</th><th>Effectif test</th></tr>{tr}</table></div>{bloc(graphiques_modele(m))}</section>
<section id="predire"><h2>4. Essayer le modèle</h2><div class="card">{formulaire(m)}</div></section>
<p class="note">Données synthétiques générées par dataset.py (graine fixe). Ne représentent pas de vrais utilisateurs.</p></main></body></html>"""
    with open(os.path.join(OUT, "rapport.html"), "w", encoding="utf-8") as f:
        f.write(html)
    print("rapport.html :", round(len(html) / 1024), "Ko")


if __name__ == "__main__":
    construire()
