import json
import os
import joblib
import numpy as np
import pandas as pd
from sklearn.compose import ColumnTransformer
from sklearn.ensemble import GradientBoostingClassifier, RandomForestClassifier
from sklearn.inspection import permutation_importance
from sklearn.linear_model import LogisticRegression
from sklearn.metrics import accuracy_score, classification_report, confusion_matrix, f1_score
from sklearn.model_selection import StratifiedKFold, cross_val_score, train_test_split
from sklearn.pipeline import Pipeline
from sklearn.preprocessing import OneHotEncoder, StandardScaler

HERE = os.path.dirname(os.path.abspath(__file__))
DATA, OUT = os.path.join(HERE, "data"), os.path.join(HERE, "output")
CATS = ["type_acteur", "ville", "materiau_pref", "canal_acquisition"]
NUMS = ["age", "anciennete_mois", "nb_annonces", "nb_depots", "nb_projets",
        "budget_mensuel", "visites_mois", "score_upcycling"]
CIBLE = "prestation_demandee"
SEED = 42


def preprocess():
    return ColumnTransformer([
        ("cat", OneHotEncoder(handle_unknown="ignore"), CATS),
        ("num", StandardScaler(), NUMS)])


def candidats():
    return {
        "Régression logistique": LogisticRegression(max_iter=2000),
        "Random Forest": RandomForestClassifier(n_estimators=300, min_samples_leaf=3, random_state=SEED, n_jobs=-1),
        "Gradient Boosting": GradientBoostingClassifier(random_state=SEED),
    }


def main():
    os.makedirs(OUT, exist_ok=True)
    df = pd.read_csv(os.path.join(DATA, "acteurs.csv"))
    X, y = df[CATS + NUMS], df[CIBLE]
    Xtr, Xte, ytr, yte = train_test_split(X, y, test_size=0.2, stratify=y, random_state=SEED)
    cv = StratifiedKFold(5, shuffle=True, random_state=SEED)

    scores, best, best_f1 = {}, None, -1
    for nom, clf in candidats().items():
        pipe = Pipeline([("prep", preprocess()), ("clf", clf)])
        f1 = cross_val_score(pipe, Xtr, ytr, cv=cv, scoring="f1_macro", n_jobs=-1)
        scores[nom] = {"cv_f1_macro": round(float(f1.mean()), 4), "cv_std": round(float(f1.std()), 4)}
        print(f"{nom:24s} CV F1 macro = {f1.mean():.3f} ± {f1.std():.3f}")
        if f1.mean() > best_f1:
            best, best_f1, best_name = pipe, f1.mean(), nom

    best.fit(Xtr, ytr)
    pred = best.predict(Xte)
    classes = list(best.classes_)
    imp = permutation_importance(best, Xte, yte, n_repeats=10, random_state=SEED, scoring="f1_macro", n_jobs=-1)
    importances = sorted(zip(CATS + NUMS, imp.importances_mean.tolist()), key=lambda x: -x[1])

    base = float((yte == ytr.mode()[0]).mean())
    metrics = {
        "modele": best_name, "classes": classes, "n_total": int(len(df)),
        "n_train": int(len(Xtr)), "n_test": int(len(Xte)),
        "accuracy": round(float(accuracy_score(yte, pred)), 4),
        "f1_macro": round(float(f1_score(yte, pred, average="macro")), 4),
        "baseline_accuracy": round(base, 4),
        "comparaison": scores,
        "rapport": classification_report(yte, pred, output_dict=True, zero_division=0),
        "matrice_confusion": confusion_matrix(yte, pred, labels=classes).tolist(),
        "importances": [(k, round(v, 4)) for k, v in importances],
        "categories": {c: sorted(df[c].unique().tolist()) for c in CATS},
        "plages": {c: [float(df[c].min()), float(df[c].max()), float(df[c].median())] for c in NUMS},
    }
    best.fit(X, y)
    joblib.dump(best, os.path.join(OUT, "model.joblib"))
    with open(os.path.join(OUT, "metrics.json"), "w", encoding="utf-8") as f:
        json.dump(metrics, f, ensure_ascii=False, indent=2)
    print(f"\nMeilleur : {best_name} | test : accuracy={metrics['accuracy']:.3f}  F1 macro={metrics['f1_macro']:.3f}"
          f"  (référence naïve {base:.3f})")


if __name__ == "__main__":
    main()
