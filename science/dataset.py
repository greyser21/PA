import os
import numpy as np
import pandas as pd

SEED = 42
DATA = os.path.join(os.path.dirname(os.path.abspath(__file__)), "data")

TYPES = ["particulier", "artisan", "entreprise", "association"]
VILLES = ["Paris", "Lyon", "Marseille", "Lille", "Bordeaux", "Nantes", "Toulouse", "Montreuil"]
MATERIAUX = ["bois", "metal", "plastique", "tissu", "verre", "carton"]
CANAUX = ["reseaux_sociaux", "bouche_a_oreille", "recherche_web", "partenaire", "evenement"]
PRESTATIONS = ["formation", "atelier", "evenement", "service"]

CATALOGUE = [
    ("Initiation à la menuiserie upcycling", "formation", 80, 12),
    ("Certification restauration de meubles", "formation", 220, 10),
    ("Formation soudure et métal recyclé", "formation", 180, 8),
    ("Gestion d'un atelier de réemploi", "formation", 150, 15),
    ("Couture et textile circulaire", "formation", 90, 14),
    ("Valoriser le verre et la céramique", "formation", 70, 12),
    ("Atelier palettes : fabriquer un salon de jardin", "atelier", 35, 16),
    ("Atelier customisation de vêtements", "atelier", 25, 18),
    ("Atelier luminaires en matériaux de récup", "atelier", 30, 14),
    ("Atelier cartonnage créatif", "atelier", 15, 20),
    ("Atelier réparation de petit électroménager", "atelier", 20, 16),
    ("Atelier jardinières en bois recyclé", "atelier", 28, 15),
    ("Journée portes ouvertes UpcycleConnect", "evenement", 0, 120),
    ("Marché de l'upcycling de printemps", "evenement", 5, 200),
    ("Conférence : économie circulaire locale", "evenement", 0, 90),
    ("Défilé de mode upcyclée", "evenement", 10, 80),
    ("Forum des artisans du réemploi", "evenement", 12, 100),
    ("Course aux déchets (collecte citoyenne)", "evenement", 0, 150),
    ("Conseil personnalisé : valoriser vos objets", "service", 40, 20),
    ("Audit réemploi pour entreprise", "service", 450, 6),
    ("Collecte à domicile d'objets volumineux", "service", 35, 30),
    ("Diagnostic matériaux d'un atelier", "service", 120, 10),
    ("Mise en relation artisans / fournisseurs", "service", 60, 25),
    ("Accompagnement projet upcycling", "service", 90, 12),
]


def _softmax_choice(rng, z):
    g = rng.gumbel(size=z.shape)
    return np.argmax(z + g, axis=1)


def generer_acteurs(n=1500, rng=None):
    rng = rng or np.random.default_rng(SEED)
    t = rng.choice(TYPES, size=n, p=[0.55, 0.20, 0.15, 0.10])
    age_mu = {"particulier": 34, "artisan": 44, "entreprise": 41, "association": 48}
    age_sd = {"particulier": 11, "artisan": 10, "entreprise": 9, "association": 13}
    age = np.array([rng.normal(age_mu[x], age_sd[x]) for x in t]).clip(16, 75).round().astype(int)
    anc = rng.exponential(10, n).clip(0, 48).round().astype(int)
    k = 1 + anc / 24
    lam = lambda d: np.array([d[x] for x in t])
    nb_annonces = rng.poisson(lam({"particulier": 2.5, "artisan": 4, "entreprise": 6, "association": 3}) * k)
    nb_depots = rng.poisson(lam({"particulier": 1.5, "artisan": 3, "entreprise": 4, "association": 2}) * k)
    nb_projets = rng.poisson(lam({"particulier": 1.5, "artisan": 3.2, "entreprise": 1.4, "association": 2.2}))
    budget = np.array([rng.lognormal(np.log(m), 0.5) for m in lam(
        {"particulier": 30, "artisan": 120, "entreprise": 400, "association": 80})]).round(0)
    visites = rng.poisson(6 + anc / 6)
    mat_w = {"particulier": [.15, .08, .12, .30, .10, .25], "artisan": [.40, .30, .05, .05, .10, .10],
             "entreprise": [.15, .30, .30, .03, .12, .10], "association": [.12, .08, .12, .28, .10, .30]}
    mat = np.array([rng.choice(MATERIAUX, p=mat_w[x]) for x in t])
    can_w = {"particulier": [.35, .30, .20, .05, .10], "artisan": [.15, .35, .20, .20, .10],
             "entreprise": [.10, .15, .30, .40, .05], "association": [.20, .20, .10, .25, .25]}
    canal = np.array([rng.choice(CANAUX, p=can_w[x]) for x in t])
    ville = rng.choice(VILLES, size=n, p=[.25, .14, .12, .10, .10, .10, .08, .11])
    score = (nb_projets * 30 + nb_depots * 8 + nb_annonces * 5 + rng.normal(0, 15, n)).clip(0).round().astype(int)

    z = lambda v: (v - v.mean()) / v.std()
    is_ = lambda name: (t == name).astype(float)
    mat_in = lambda *m: np.isin(mat, m).astype(float)
    can_in = lambda *c: np.isin(canal, c).astype(float)
    zf = -0.1 + 1.1 * is_("artisan") + 0.6 * is_("entreprise") + 0.40 * z(nb_projets) + 0.50 * z(np.log1p(budget))
    za = -0.1 + 0.6 * is_("particulier") + 0.5 * mat_in("bois", "tissu", "carton") - 0.35 * z(age) + 0.25 * z(visites)
    ze = 0.2 + 1.0 * is_("association") + 0.5 * can_in("evenement", "partenaire") + 0.30 * z(anc) \
        + 0.25 * is_("particulier") * (z(age) < 0)
    zs = 0.0 + 0.9 * is_("entreprise") + 0.45 * z(np.log1p(budget)) + 0.35 * z(nb_depots) \
        + 0.3 * is_("artisan") * mat_in("metal")
    cls = _softmax_choice(rng, np.column_stack([zf, za, ze, zs]) * 1.8)
    df = pd.DataFrame({
        "id": np.arange(1, n + 1), "type_acteur": t, "ville": ville, "age": age,
        "anciennete_mois": anc, "nb_annonces": nb_annonces, "nb_depots": nb_depots,
        "nb_projets": nb_projets, "materiau_pref": mat, "budget_mensuel": budget,
        "visites_mois": visites, "canal_acquisition": canal, "score_upcycling": score,
        "prestation_demandee": np.array(PRESTATIONS)[cls]})
    return df


def generer_prestations(rng):
    debut = pd.Timestamp("2026-01-10")
    rows = []
    for i, (titre, typ, prix, places) in enumerate(CATALOGUE, start=1):
        d = debut + pd.Timedelta(days=int(i * 365 / len(CATALOGUE) * 0.92 + rng.integers(0, 6)))
        sessions = int(rng.integers(3, 7))
        rows.append((i, titre, typ, prix, places, sessions, d.date().isoformat()))
    return pd.DataFrame(rows, columns=["id", "titre", "type", "prix", "places", "sessions", "date"])


def generer_inscriptions(acteurs, prestations, rng, n_cible=4500):
    popularite = rng.uniform(0.6, 1.6, len(prestations))
    rows = []
    restantes = dict(zip(prestations["id"].astype(int), (prestations["places"] * prestations["sessions"]).astype(int)))
    for _ in range(n_cible):
        a = acteurs.iloc[rng.integers(0, len(acteurs))]
        w = popularite * np.where(prestations["type"].values == a["prestation_demandee"], 3.0, 1.0)
        i = rng.choice(len(prestations), p=w / w.sum())
        p = prestations.iloc[i]
        if restantes[int(p["id"])] <= 0:
            continue
        restantes[int(p["id"])] -= 1
        date_p = pd.Timestamp(p["date"])
        date_i = min(date_p + pd.Timedelta(days=int(rng.integers(-35, 35 * int(p["sessions"])))), pd.Timestamp("2026-12-09"))
        statut = "annulee" if rng.random() < 0.09 else ("absente" if rng.random() < 0.07 else "presente")
        note = int(np.clip(round(rng.normal(4.1, 0.9)), 1, 5)) if statut == "presente" else None
        rows.append((a["id"], int(p["id"]), p["type"], date_i.date().isoformat(), statut, note, float(p["prix"])))
    ins = pd.DataFrame(rows, columns=["acteur_id", "prestation_id", "type", "date_inscription", "statut", "note", "prix"])
    ins = ins.sort_values("date_inscription").reset_index(drop=True)
    ins.insert(0, "id", np.arange(1, len(ins) + 1))
    vu, re = set(), []
    for _, r in ins.iterrows():
        cle = (r["acteur_id"], r["type"])
        re.append(int(cle in vu))
        if r["statut"] != "annulee":
            vu.add(cle)
    ins["reinscription"] = re
    return ins


def main():
    os.makedirs(DATA, exist_ok=True)
    rng = np.random.default_rng(SEED)
    acteurs = generer_acteurs(1500, rng)
    prestations = generer_prestations(rng)
    ins = generer_inscriptions(acteurs, prestations, rng)
    acteurs.to_csv(os.path.join(DATA, "acteurs.csv"), index=False)
    prestations.to_csv(os.path.join(DATA, "prestations.csv"), index=False)
    ins.to_csv(os.path.join(DATA, "inscriptions.csv"), index=False)
    print(f"dataset : {len(acteurs)} acteurs, {len(prestations)} prestations, {len(ins)} inscriptions")
    print(acteurs["prestation_demandee"].value_counts().to_string())


if __name__ == "__main__":
    main()
