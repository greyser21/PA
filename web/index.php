<?php
session_start();
function api($method, $path, $data = null) {
    $ch = curl_init(getenv('API_URL') . $path);
    $h = ['Content-Type: application/json'];
    if (!empty($_SESSION['token'])) $h[] = 'Authorization: Bearer ' . $_SESSION['token'];
    curl_setopt_array($ch, [CURLOPT_RETURNTRANSFER => true, CURLOPT_CUSTOMREQUEST => $method, CURLOPT_HTTPHEADER => $h]);
    if ($data !== null) curl_setopt($ch, CURLOPT_POSTFIELDS, json_encode($data));
    $r = curl_exec($ch); $code = curl_getinfo($ch, CURLINFO_HTTP_CODE); curl_close($ch);
    return [$code, json_decode($r, true)];
}
if (isset($_GET['lang'])) $_SESSION['lang'] = preg_replace('/[^a-z-]/', '', $_GET['lang']);
$lang = $_SESSION['lang'] ?? 'fr';
[, $T] = api('GET', "/api/translations/$lang");
function e($s) { return htmlspecialchars((string)$s); }
function t($k) { global $T; return e($T[$k] ?? $k); }
$NAV = ['particulier' => [['/deposer', 'post'], ['/conteneurs', 'containers'], ['/mes-annonces', 'my_ads'], ['/catalogue', 'catalog'], ['/planning', 'planning']],
        'professionnel' => [['/annonces', 'ads'], ['/recuperer', 'retrieve'], ['/catalogue', 'catalog'], ['/planning', 'planning'], ['/abonnement', 'subscribe']],
        'salarie' => [['/salarie/activites', 'my_activities'], ['/planning', 'planning']],
        'admin' => [['/admin', 'pending'], ['/admin/depots', 'admin_deposits'], ['/admin/activites', 'admin_activities'], ['/admin/utilisateurs', 'users'], ['/planning', 'planning']]];
function acts($list, $mode = 'plain') {
    $h = '';
    foreach ($list ?: [] as $a) {
        $h .= '<div class="card"><h3>'.e($a['titre']).'</h3><small>'.t($a['type']).' · '.e($a['debut']).' · '.e($a['lieu']).' · '.($a['prix'] > 0 ? e($a['prix']).' €' : t('free')).($mode === 'mine' ? ' · '.t('status').' : '.e($a['statut']) : '').'</small><p>'.e($a['description']).'</p>';
        if ($mode === 'catalog') $h .= ($a['inscrits'] >= $a['places']) ? '<b>'.t('full').'</b>' : '<form method="post" action="/inscrire"><input type="hidden" name="id" value="'.e($a['id']).'"><button>'.t('enroll').'</button></form>';
        if ($mode === 'review') $h .= '<form method="post"><input type="hidden" name="id" value="'.e($a['id']).'"><button name="action" value="valider">'.t('validate').'</button> <button name="action" value="refuser" style="background:#b71c1c">'.t('reject').'</button></form>';
        $h .= '</div>';
    }
    return $h;
}
function layout($body) {
    global $lang;
    [, $langs] = api('GET', '/api/langues');
    echo '<!doctype html><html lang="'.e($lang).'"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>UpcycleConnect</title>
<style>@font-face{font-family:"DM Sans";font-weight:400;src:url("/fonts/dm-sans-latin-400-normal.woff2") format("woff2")}
@font-face{font-family:"DM Sans";font-weight:700;src:url("/fonts/dm-sans-latin-700-normal.woff2") format("woff2")}
@font-face{font-family:"Bricolage Grotesque";font-weight:700;src:url("/fonts/bricolage-grotesque-latin-700-normal.woff2") format("woff2")}
:root{--forest:#123B28;--green:#1F7A4D;--mint:#E6F1E8;--cream:#F7F8F3;--ink:#18231C;--muted:#56655B;--line:#DCE5DD}
body{font-family:"DM Sans",system-ui,sans-serif;margin:0;color:var(--ink);background:var(--cream)}
h1,h2,h3{font-family:"Bricolage Grotesque","DM Sans",sans-serif;letter-spacing:-.02em}
header{background:var(--forest);padding:12px 24px;display:flex;gap:18px;align-items:center;flex-wrap:wrap}
header a{color:#fff;text-decoration:none;font-weight:500}
.brand{margin-right:auto;display:flex;align-items:center;gap:10px;font-family:"Bricolage Grotesque",sans-serif;font-size:1.25em;font-weight:700}
.brand img{width:34px;height:34px;border-radius:8px}
main{max-width:960px;margin:28px auto;padding:0 16px}a{color:var(--green)}
.card{background:#fff;border:1px solid var(--line);border-radius:14px;padding:16px 20px;margin:12px 0}.card h3{margin:0 0 6px}
.grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(200px,1fr));gap:14px;margin:14px 0}
.stat b{display:block;font-size:2em;color:var(--green)}.tile{font-weight:700;text-decoration:none;background:var(--mint)}
.hero{background:var(--forest);color:#fff;border-radius:18px;padding:44px 32px;margin-bottom:28px}.hero h1{font-size:2.3em;margin:0 0 8px}.hero p{opacity:.85;margin:0 0 18px}
.muted,small{color:var(--muted)}.ok{color:var(--green)}.err{color:#b71c1c}
input,select,textarea,button{padding:10px;margin:4px 0;font:inherit;border:1px solid var(--line);border-radius:8px}
form.col{display:flex;flex-direction:column;max-width:440px}button{background:var(--green);color:#fff;border:0;cursor:pointer;font-weight:700}</style></head><body>
<header><a class="brand" href="/"><img src="/logo.jpg" alt="">UpcycleConnect</a><a href="/annonces">'.t('ads').'</a>';
    if (!empty($_SESSION['token'])) {
        echo '<a href="/espace">'.t('space').'</a>';
        foreach ($GLOBALS['NAV'][$_SESSION['role'] ?? ''] ?? [] as $l) echo '<a href="'.$l[0].'">'.t($l[1]).'</a>';
        echo '<a href="/logout">'.t('logout').'</a>';
    } else echo '<a href="/login">'.t('login').'</a><a href="/inscription">'.t('register').'</a>';
    echo '<span>'; foreach (($langs ?: []) as $l) echo '<a href="?lang='.e($l['lang']).'">'.strtoupper(e($l['lang'])).'</a> ';
    echo '</span></header><main>'.$body.'</main></body></html>';
}
function ads($list, $admin = false) {
    $h = '';
    foreach ($list ?: [] as $a) {
        $h .= '<div class="card"><h3><a href="/annonce?id='.e($a['id']).'">'.e($a['titre']).'</a></h3><p>'.e($a['description']).'</p><small>'.e($a['materiau']).' · '.e($a['ville']).' · '
            .($a['type'] === 'don' ? t('donation') : e($a['prix']).' €').'</small>';
        if (!$admin && $a['type'] === 'vente' && ($_SESSION['role'] ?? '') === 'professionnel') $h .= '<form method="post" action="/acheter"><input type="hidden" name="id" value="'.e($a['id']).'"><button>'.t('buy').'</button></form>';
        if ($admin) $h .= '<form method="post" action="/admin"><input type="hidden" name="id" value="'.e($a['id']).'"><button name="action" value="valider">'.t('validate').'</button> <button name="action" value="refuser" style="background:#b71c1c">'.t('reject').'</button></form>';
        $h .= '</div>';
    }
    return $h;
}
function pay($p) {
    [$c, $r] = api('POST', '/api/paiements/checkout', $p);
    if ($c === 200 && !empty($r['url'])) { header('Location: ' . $r['url']); exit; }
    layout('<p style="color:#b71c1c">Erreur / Error</p>');
}
$path = parse_url($_SERVER['REQUEST_URI'], PHP_URL_PATH);
$post = $_SERVER['REQUEST_METHOD'] === 'POST';
$msg = '';
switch ($path) {
    case '/':
        $in = !empty($_SESSION['token']);
        $sp = [['sp_user', 'sp_user_d', $in ? '/espace' : '/inscription'], ['sp_pro', 'sp_pro_d', $in ? '/espace' : '/inscription'],
               ['sp_staff', 'sp_staff_d', $in ? '/espace' : '/login'], ['sp_admin', 'sp_admin_d', $in ? '/espace' : '/login']];
        $h = '<section class="hero"><h1>'.t('hero_title').'</h1><p>'.t('hero_sub').'</p><form action="/annonces"><input name="materiau" placeholder="'.t('material').'"> <input name="ville" placeholder="'.t('city').'"> <button>'.t('search').'</button></form></section><h2>'.t('spaces_title').'</h2><div class="grid">';
        foreach ($sp as $x) $h .= '<a class="card tile" href="'.$x[2].'"><h3>'.t($x[0]).'</h3><span class="muted">'.t($x[1]).'</span></a>';
        layout($h.'</div>');
        break;
    case '/annonces':
        [, $list] = api('GET', '/api/annonces?' . http_build_query(['materiau' => $_GET['materiau'] ?? '', 'ville' => $_GET['ville'] ?? '']));
        layout('<h1>'.t('ads').'</h1><form><input name="materiau" placeholder="'.t('material').'" value="'.e($_GET['materiau'] ?? '').'"> <input name="ville" placeholder="'.t('city').'" value="'.e($_GET['ville'] ?? '').'"> <button>'.t('search').'</button></form>' . ads($list));
        break;
    case '/login':
        if ($post) {
            [$c, $r] = api('POST', '/api/login', ['email' => $_POST['email'], 'password' => $_POST['password']]);
            if ($c === 200) { $_SESSION['token'] = $r['token']; $_SESSION['role'] = $r['role']; header('Location: /espace'); exit; }
            $msg = '<p style="color:#b71c1c">Erreur / Error</p>';
        }
        layout('<h1>'.t('login').'</h1>'.$msg.'<form method="post" class="col"><input name="email" type="email" placeholder="Email" required><input name="password" type="password" placeholder="'.t('password').'" required><button>'.t('login').'</button></form>');
        break;
    case '/inscription':
        if ($post) {
            [$c] = api('POST', '/api/register', ['email' => $_POST['email'], 'password' => $_POST['password'], 'role' => $_POST['role']]);
            if ($c === 201) { header('Location: /login'); exit; }
            $msg = '<p style="color:#b71c1c">Erreur / Error</p>';
        }
        layout('<h1>'.t('register').'</h1>'.$msg.'<form method="post" class="col"><input name="email" type="email" placeholder="Email" required><input name="password" type="password" minlength="6" placeholder="'.t('password').'" required><select name="role"><option value="particulier">Particulier</option><option value="professionnel">Professionnel / Artisan</option></select><button>'.t('register').'</button></form>');
        break;
    case '/deposer':
        if (($_SESSION['role'] ?? '') !== 'particulier') { header('Location: /espace'); exit; }
        if ($post) {
            api('POST', '/api/annonces', ['titre' => $_POST['titre'], 'description' => $_POST['description'], 'type' => $_POST['type'], 'materiau' => $_POST['materiau'], 'ville' => $_POST['ville'], 'prix' => (float)$_POST['prix']]);
            $msg = '<p style="color:#2e7d32">'.t('pending_msg').'</p>';
        }
        layout('<h1>'.t('post').'</h1>'.$msg.'<form method="post" class="col"><input name="titre" placeholder="'.t('title').'" required><textarea name="description" placeholder="'.t('desc').'"></textarea><input name="materiau" placeholder="'.t('material').'"><input name="ville" placeholder="'.t('city').'"><select name="type"><option value="don">'.t('donation').'</option><option value="vente">'.t('sale').'</option></select><input name="prix" type="number" step="0.01" value="0"><button>'.t('submit').'</button></form>');
        break;
    case '/admin':
        if (($_SESSION['role'] ?? '') !== 'admin') { http_response_code(403); layout('<h1>403</h1>'); break; }
        if ($post) api('POST', '/api/admin/annonces/' . (int)$_POST['id'] . '/' . ($_POST['action'] === 'refuser' ? 'refuser' : 'valider'));
        [, $list] = api('GET', '/api/admin/annonces');
        layout('<h1>'.t('pending').'</h1>' . ads($list, true));
        break;
    case '/conteneurs':
        if (($_SESSION['role'] ?? '') !== 'particulier') { header('Location: /espace'); exit; }
        if ($post) {
            if (isset($_POST['deposer'])) api('POST', '/api/depots/' . (int)$_POST['deposer'] . '/deposer');
            else api('POST', '/api/depots', ['conteneur_id' => (int)$_POST['conteneur_id'], 'objet' => $_POST['objet'], 'description' => $_POST['description']]);
        }
        [, $cs] = api('GET', '/api/conteneurs'); [, $mine] = api('GET', '/api/depots/mine');
        $opts = ''; foreach ($cs ?: [] as $c) $opts .= '<option value="'.e($c['id']).'">'.e($c['nom']).' – '.e($c['adresse']).'</option>';
        $h = '<h1>'.t('containers').'</h1><form method="post" class="col"><select name="conteneur_id">'.$opts.'</select><input name="objet" placeholder="'.t('object').'" required><textarea name="description" placeholder="'.t('desc').'"></textarea><button>'.t('request').'</button></form><h2>'.t('my_requests').'</h2>';
        foreach ($mine ?: [] as $d) {
            $h .= '<div class="card"><b>'.e($d['objet']).'</b> · '.t('status').' : '.e($d['statut']);
            if ($d['statut'] === 'valide') $h .= '<br>'.t('open_code').' : <b>'.e($d['code_ouverture']).'</b> · '.t('barcode').' : <b>'.e($d['code_barre']).'</b><form method="post"><button name="deposer" value="'.e($d['id']).'">'.t('mark_deposited').'</button></form>';
            $h .= '</div>';
        }
        layout($h);
        break;
    case '/recuperer':
        if (!in_array($_SESSION['role'] ?? '', ['professionnel', 'admin'])) { http_response_code(403); layout('<h1>403</h1>'); break; }
        if ($post) { [$c] = api('POST', '/api/depots/recuperer', ['code_barre' => trim($_POST['code_barre'])]); $msg = $c === 200 ? '<p style="color:#2e7d32">OK</p>' : '<p style="color:#b71c1c">Introuvable / Not found</p>'; }
        [, $list] = api('GET', '/api/depots/disponibles');
        $h = '<h1>'.t('available').'</h1>'.$msg.'<form method="post" class="col"><input name="code_barre" placeholder="'.t('scan').'" required><button>'.t('retrieve').'</button></form>';
        foreach ($list ?: [] as $d) $h .= '<div class="card"><b>'.e($d['objet']).'</b> – '.e($d['conteneur']).'<p>'.e($d['description']).'</p></div>';
        layout($h);
        break;
    case '/admin/depots':
        if (($_SESSION['role'] ?? '') !== 'admin') { http_response_code(403); layout('<h1>403</h1>'); break; }
        if ($post) api('POST', '/api/admin/depots/' . (int)$_POST['id'] . '/' . ($_POST['action'] === 'refuser' ? 'refuser' : 'valider'));
        [, $list] = api('GET', '/api/admin/depots');
        $h = '<h1>'.t('admin_deposits').'</h1>';
        foreach ($list ?: [] as $d) $h .= '<div class="card"><b>'.e($d['objet']).'</b> – '.e($d['conteneur']).'<p>'.e($d['description']).'</p><form method="post"><input type="hidden" name="id" value="'.e($d['id']).'"><button name="action" value="valider">'.t('validate').'</button> <button name="action" value="refuser" style="background:#b71c1c">'.t('reject').'</button></form></div>';
        layout($h);
        break;
    case '/acheter':
        if (!$post || empty($_SESSION['token'])) { header('Location: /'); exit; }
        pay(['type' => 'objet', 'id' => (int)$_POST['id']]);
        break;
    case '/abonnement':
        if (($_SESSION['role'] ?? '') !== 'professionnel') { http_response_code(403); layout('<h1>403</h1>'); break; }
        if ($post) { pay(['type' => 'abonnement']); break; }
        layout('<h1>'.t('subscribe').'</h1><form method="post"><button>'.t('subscribe').'</button></form>');
        break;
    case '/paiement/succes':
        layout('<h1>'.t('payment_ok').'</h1>');
        break;
    case '/paiement/annule':
        layout('<h1>'.t('payment_cancel').'</h1>');
        break;
    case '/stripe/webhook': // transmet à l'API Go (corps brut + signature)
        $ch = curl_init(getenv('API_URL') . '/api/stripe/webhook');
        curl_setopt_array($ch, [CURLOPT_POST => true, CURLOPT_POSTFIELDS => file_get_contents('php://input'), CURLOPT_RETURNTRANSFER => true,
            CURLOPT_HTTPHEADER => ['Stripe-Signature: ' . ($_SERVER['HTTP_STRIPE_SIGNATURE'] ?? '')]]);
        curl_exec($ch); http_response_code(curl_getinfo($ch, CURLINFO_HTTP_CODE)); exit;
    case '/espace':
        if (empty($_SESSION['token'])) { header('Location: /login'); exit; }
        [, $d] = api('GET', '/api/dashboard');
        $h = '<h1>'.t('space').(!empty($d['name']) ? ' · '.e($d['name']) : '').'</h1><p class="muted">'.e($d['email'] ?? '').' · '.e($d['role'] ?? '').'</p><div class="grid">';
        foreach ($d['stats'] ?? [] as $s) $h .= '<div class="card stat"><b>'.e($s['value']).'</b>'.t($s['key']).'</div>';
        $h .= '</div><div class="grid">';
        foreach ($GLOBALS['NAV'][$d['role'] ?? ''] ?? [] as $l) $h .= '<a class="card tile" href="'.$l[0].'">'.t($l[1]).'</a>';
        layout($h.'</div>');
        break;
    case '/mes-annonces':
        if (($_SESSION['role'] ?? '') !== 'particulier') { header('Location: /espace'); exit; }
        [, $list] = api('GET', '/api/mes-annonces');
        $h = '<h1>'.t('my_ads').'</h1>';
        foreach ($list ?: [] as $a) $h .= '<div class="card"><h3><a href="/annonce?id='.e($a['id']).'">'.e($a['titre']).'</a></h3><small>'.t('status').' : '.e($a['statut']).' · '.e($a['materiau']).' · '.e($a['ville']).'</small></div>';
        layout($h);
        break;
    case '/annonce':
        [$c, $a] = api('GET', '/api/annonces/' . (int)($_GET['id'] ?? 0));
        if ($c !== 200) { http_response_code(404); layout('<h1>404</h1>'); break; }
        layout('<h1>'.e($a['titre']).'</h1><p>'.nl2br(e($a['description'])).'</p><p class="muted">'.e($a['materiau']).' · '.e($a['ville']).' · '.($a['type'] === 'don' ? t('donation') : e($a['prix']).' €').' · '.e($a['statut']).'</p>');
        break;
    case '/admin/utilisateurs':
        if (($_SESSION['role'] ?? '') !== 'admin') { http_response_code(403); layout('<h1>403</h1>'); break; }
        if ($post) { [$c] = api('POST', '/api/admin/users', ['email' => $_POST['email'], 'password' => $_POST['password'], 'role' => $_POST['role']]); $msg = $c === 201 ? '<p class="ok">OK</p>' : '<p class="err">Erreur / Error</p>'; }
        [, $list] = api('GET', '/api/admin/users');
        $h = '<h1>'.t('users').'</h1>'.$msg.'<form method="post" class="col"><input name="email" type="email" placeholder="Email" required><input name="password" type="password" minlength="6" placeholder="'.t('password').'" required><select name="role"><option value="particulier">Particulier</option><option value="professionnel">Professionnel</option><option value="salarie">Salarié</option><option value="admin">Admin</option></select><button>'.t('create').'</button></form>';
        foreach ($list ?: [] as $u) $h .= '<div class="card">'.e($u['email']).' · <b>'.e($u['role']).'</b></div>';
        layout($h);
        break;
    case '/catalogue':
        if (!in_array($_SESSION['role'] ?? '', ['particulier', 'professionnel'])) { header('Location: /espace'); exit; }
        [, $list] = api('GET', '/api/activites');
        layout('<h1>'.t('catalog').'</h1>'.acts($list, 'catalog'));
        break;
    case '/inscrire':
        if (!$post || empty($_SESSION['token'])) { header('Location: /catalogue'); exit; }
        [$c] = api('POST', '/api/activites/' . (int)$_POST['id'] . '/inscription');
        if ($c === 402) { pay(['type' => 'formation', 'id' => (int)$_POST['id']]); break; }
        header('Location: ' . ($c === 201 ? '/planning' : '/catalogue')); exit;
    case '/planning':
        if (empty($_SESSION['token'])) { header('Location: /login'); exit; }
        [, $list] = api('GET', '/api/planning');
        layout('<h1>'.t('planning').'</h1>'.acts($list));
        break;
    case '/salarie/activites':
        if (($_SESSION['role'] ?? '') !== 'salarie') { header('Location: /espace'); exit; }
        if ($post) { api('POST', '/api/activites', ['type' => $_POST['type'], 'titre' => $_POST['titre'], 'description' => $_POST['description'], 'prix' => (float)$_POST['prix'], 'places' => (int)$_POST['places'], 'debut' => str_replace('T', ' ', $_POST['debut']), 'lieu' => $_POST['lieu']]); $msg = '<p class="ok">'.t('activity_sent').'</p>'; }
        [, $list] = api('GET', '/api/salarie/activites');
        layout('<h1>'.t('my_activities').'</h1>'.$msg.'<form method="post" class="col"><select name="type"><option value="formation">'.t('formation').'</option><option value="atelier">'.t('atelier').'</option><option value="evenement">'.t('evenement').'</option></select><input name="titre" placeholder="'.t('title').'" required><textarea name="description" placeholder="'.t('desc').'"></textarea><input name="prix" type="number" step="0.01" min="0" value="0" title="'.t('price').'"><input name="places" type="number" min="1" value="10"><input name="debut" type="datetime-local" required><input name="lieu" placeholder="'.t('location').'"><button>'.t('submit').'</button></form>'.acts($list, 'mine'));
        break;
    case '/admin/activites':
        if (($_SESSION['role'] ?? '') !== 'admin') { http_response_code(403); layout('<h1>403</h1>'); break; }
        if ($post) api('POST', '/api/admin/activites/' . (int)$_POST['id'] . '/' . ($_POST['action'] === 'refuser' ? 'refuser' : 'valider'));
        [, $list] = api('GET', '/api/admin/activites');
        layout('<h1>'.t('admin_activities').'</h1>'.acts($list, 'review'));
        break;
    case '/logout':
        session_destroy(); header('Location: /'); exit;
    default:
        http_response_code(404); layout('<h1>404</h1>');
}
