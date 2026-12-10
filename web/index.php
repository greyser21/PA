<?php
// Point d'entrée unique (URL rewriting via .htaccess). Même code pour le site (APP_MODE=site) et le back-office (APP_MODE=admin).
require __DIR__ . '/inc/core.php';
foreach (['pages_public', 'pages_client', 'pages_admin'] as $f) require __DIR__ . '/inc/' . $f . '.php';

if (isset($_GET['lang'])) { $_SESSION['lang'] = preg_replace('/[^a-zA-Z-]/', '', $_GET['lang']); }
$lang = $_SESSION['lang'] ?? 'fr';
[$tc, $T] = api('GET', '/api/translations/' . rawurlencode($lang));
if ($tc !== 200 || !is_array($T)) { // API injoignable
    http_response_code(503);
    echo '<!doctype html><meta charset="utf-8"><title>503</title><body style="font-family:sans-serif;text-align:center;margin-top:15vh"><h1>503</h1><p>Service temporairement indisponible. Please try again in a moment.</p></body>';
    exit;
}

$path = rtrim(parse_url($_SERVER['REQUEST_URI'], PHP_URL_PATH), '/') ?: '/';
$post = $_SERVER['REQUEST_METHOD'] === 'POST';
$C = ['particulier', 'professionnel']; $ALL = '*';

// chemin => [rôles autorisés (null = public, '*' = tout compte connecté), fonction, POST uniquement ?]
$R = [
    '/login' => [null, 'page_login'], '/logout' => [null, 'page_logout'],
    '/annonce' => [null, 'page_annonce'],
    '/annonce/supprimer' => [['particulier', 'admin'], 'do_annonce_delete', true],
    '/profil' => [$ALL, 'page_profil'], '/notifications' => [$ALL, 'page_notifications'], '/documents/pdf' => [$ALL, 'page_doc_pdf'],
    '/planning' => [$ALL, 'page_planning'],
    '/forum' => [$ALL, 'page_forum'], '/forum/sujet' => [$ALL, 'page_forum_sujet'],
    '/forum/repondre' => [$ALL, fn() => do_forum('repondre'), true], '/forum/masquer' => [['salarie', 'admin'], fn() => do_forum('masquer'), true], '/forum/cacher' => [['salarie', 'admin'], fn() => do_forum('cacher'), true],
    '/projet' => [['particulier', 'professionnel', 'admin'], 'page_projet'],
    '/salarie/inscrits' => [['salarie', 'admin'], 'page_sal_inscrits'],
];
if ($APP_MODE === 'site') {
    $R += [
        '/' => [null, 'page_home'], '/annonces' => [null, 'page_annonces'], '/inscription' => [null, 'page_inscription'],
        '/paiement/succes' => [$ALL, 'page_pay_ok'], '/paiement/annule' => [$ALL, 'page_pay_cancel'],
        '/stripe/webhook' => [null, 'page_webhook', true],
        '/espace' => [['particulier', 'professionnel', 'salarie'], 'page_espace'], '/tutoriel/vu' => [$ALL, 'page_tuto_seen', true],
        '/documents' => [$C, 'page_documents'],
        '/conseils' => [$ALL, fn() => page_contenus('conseil')], '/news' => [$ALL, fn() => page_contenus('news')],
        '/deposer' => [['particulier'], 'page_deposer'], '/mes-annonces' => [['particulier'], 'page_mes_annonces'], '/annonce/modifier' => [['particulier'], 'page_annonce_modifier'],
        '/conteneurs' => [['particulier'], 'page_conteneurs'], '/recuperer' => [['professionnel'], 'page_recuperer'],
        '/acheter' => [['professionnel'], 'do_buy', true],
        '/catalogue' => [$C, 'page_catalogue'], '/inscrire' => [$C, 'do_inscrire', true], '/desinscrire' => [$C, 'do_desinscrire', true],
        '/projets' => [$C, 'page_projets'], '/score' => [$C, 'page_score'], '/communaute' => [$C, 'page_communaute'],
        '/contrats' => [['professionnel'], 'page_contrats'], '/contrat/payer' => [['professionnel'], 'do_contrat_payer', true],
        '/salarie/activites' => [['salarie'], 'page_sal_activites'], '/salarie/activite' => [['salarie'], 'page_sal_activite'],
        '/salarie/activite/supprimer' => [['salarie'], fn() => act('DELETE', '/api/salarie/activites/' . pid(), null, 'deleted', '/salarie/activites'), true],
        '/salarie/contenus' => [['salarie'], 'page_sal_contenus'],
        '/salarie/contenu/supprimer' => [['salarie'], fn() => act('DELETE', '/api/contenus/' . pid(), null, 'deleted', '/salarie/contenus'), true],
    ];
    foreach (['etape', 'etape/supprimer', 'objet', 'objet/retirer', 'terminer', 'partager', 'supprimer'] as $a) $R['/projet/' . $a] = [$C, fn() => do_projet_action($a), true];
} else {
    $A = ['admin'];
    $R += [
        '/' => [null, fn() => redirect(logged() ? '/admin' : '/login')], '/admin' => [$A, 'page_admin'],
        '/admin/annonces' => [$A, 'page_adm_annonces'], '/admin/annonce' => [$A, 'do_adm_annonce', true],
        '/admin/depots' => [$A, 'page_adm_depots'], '/admin/depot' => [$A, 'do_adm_depot', true],
        '/admin/conteneurs' => [$A, 'page_adm_conteneurs'], '/admin/conteneur/supprimer' => [$A, fn() => act('DELETE', '/api/admin/conteneurs/' . pid(), null, 'deleted', '/admin/conteneurs'), true],
        '/admin/codes' => [$A, 'page_adm_codes'], '/admin/code/regenerer' => [$A, fn() => act('POST', '/api/admin/depots/' . pid() . '/regenerer', null, 'saved', '/admin/codes'), true],
        '/admin/activites' => [$A, 'page_adm_activites'], '/admin/activite' => [$A, fn() => $post ? do_adm_activite() : page_adm_activite_edit()],
        '/admin/catalogue' => [$A, 'page_adm_catalogue'], '/admin/catalogue/supprimer' => [$A, fn() => act('DELETE', '/api/admin/catalogue/' . pid(), null, 'deleted', '/admin/catalogue'), true],
        '/admin/utilisateurs' => [$A, 'page_adm_users'], '/admin/utilisateur/supprimer' => [$A, fn() => act('DELETE', '/api/admin/users/' . pid(), null, 'deleted', '/admin/utilisateurs'), true],
        '/admin/contrats' => [$A, 'page_adm_contrats'], '/admin/contrat' => [$A, 'do_adm_contrat', true],
        '/admin/finance' => [$A, 'page_adm_finance'], '/admin/charge/supprimer' => [$A, fn() => act('DELETE', '/api/admin/charges/' . pid(), null, 'deleted', '/admin/finance'), true],
        '/admin/documents' => [$A, 'page_adm_documents'], '/admin/notifications' => [$A, 'page_adm_notifications'],
        '/admin/communaute' => [$A, 'page_communaute'], '/admin/projet/avant' => [$A, fn() => act('POST', '/api/admin/projets/' . pid() . '/avant', null, 'saved', '/projet?id=' . pid()), true],
        '/admin/traductions' => [$A, 'page_adm_traductions'],
    ];
}

if (!isset($R[$path])) error_page(404);
[$roles, $fn] = $R[$path]; $postOnly = $R[$path][2] ?? false;
if ($roles !== null) {
    if (!logged()) { flash('err', tr('login_required')); redirect('/login'); }
    if (is_array($roles) && !in_array(role(), $roles, true)) error_page(403);
}
if ($postOnly && !$post) redirect('/');
if ($post && $path !== '/stripe/webhook') csrf_check();
$fn();
