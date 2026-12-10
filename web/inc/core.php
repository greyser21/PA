<?php
// Noyau commun : session, appels API, traductions, mise en page. Le même code sert le site (APP_MODE=site) et le back-office (APP_MODE=admin).
$APP_MODE = getenv('APP_MODE') === 'admin' ? 'admin' : 'site';
ini_set('display_errors', '0');
session_name($APP_MODE === 'admin' ? 'uc_admin' : 'uc_site');
session_set_cookie_params(['httponly' => true, 'samesite' => 'Lax', 'path' => '/']);
session_start();

function api($method, $path, $data = null, $token = null) {
    $ch = curl_init((getenv('API_URL') ?: 'http://api:8080') . $path);
    $h = ['Content-Type: application/json'];
    $tok = $token ?? ($_SESSION['token'] ?? '');
    if ($tok !== '') $h[] = 'Authorization: Bearer ' . $tok;
    curl_setopt_array($ch, [CURLOPT_RETURNTRANSFER => true, CURLOPT_CUSTOMREQUEST => $method, CURLOPT_HTTPHEADER => $h, CURLOPT_TIMEOUT => 20, CURLOPT_CONNECTTIMEOUT => 5]);
    if ($data !== null) curl_setopt($ch, CURLOPT_POSTFIELDS, json_encode($data));
    $r = curl_exec($ch); $code = (int)curl_getinfo($ch, CURLINFO_HTTP_CODE); curl_close($ch);
    return [$code, $r === false ? null : json_decode($r, true)];
}
function e($s) { return htmlspecialchars((string)$s, ENT_QUOTES, 'UTF-8'); }
function miss($k) { if (($f = getenv('UC_I18N_LOG')) && !isset($GLOBALS['T'][$k])) file_put_contents($f, $k . "\n", FILE_APPEND); }
function t($k) { global $T; miss($k); return e($T[$k] ?? $k); }
function tr($k) { global $T; miss($k); return $T[$k] ?? $k; }   // version non échappée   // version non échappée (pour les attributs déjà échappés par e())
function redirect($u) { header('Location: ' . $u); exit; }
function money($v) { return number_format((float)$v, 2, ',', ' ') . ' €'; }
function dt($v) { return $v ? e(substr((string)$v, 0, 16)) : ''; }
function role() { return $_SESSION['role'] ?? ''; }
function logged() { return !empty($_SESSION['token']); }

// Messages affichés une fois après une redirection
function flash($type, $text) { $_SESSION['flash'][] = [$type, $text]; }
function api_err($code, $r) {
    global $T;
    $k = 'err_' . preg_replace('/[^a-z_]/', '_', strtolower((string)($r['error'] ?? '')));
    return $T[$k] ?? ($T['err_generic'] ?? 'Erreur');
}
// Appelle l'API puis affiche un message de succès ou d'erreur ; redirige ensuite (modèle POST-redirect-GET)
function act($method, $path, $data, $okKey, $to) {
    [$c, $r] = api($method, $path, $data);
    if ($c >= 200 && $c < 300) flash('ok', tr($okKey)); else flash('err', api_err($c, $r));
    redirect($to);
}

// Un seul appel dashboard par requête : sert au menu (notifications non lues) et au tutoriel
function dash() {
    static $d = null;
    if ($d === null) {
        [$c, $r] = api('GET', '/api/dashboard');
        if ($c === 401) { session_destroy(); redirect('/login'); }
        $d = $r ?: [];
    }
    return $d;
}

// CSRF
function csrf() { if (empty($_SESSION['csrf'])) $_SESSION['csrf'] = bin2hex(random_bytes(16)); return $_SESSION['csrf']; }
function csrf_check() {
    $t = $_POST['_csrf'] ?? ($_SERVER['HTTP_X_CSRF'] ?? '');
    if (!hash_equals(csrf(), (string)$t)) { http_response_code(403); error_page(403); }
}

function error_page($code) {
    http_response_code($code);
    $msg = [403 => 'err_403', 404 => 'err_404', 500 => 'err_500', 503 => 'err_503'][$code] ?? 'err_500';
    layout('<div class="card center"><h1>' . (int)$code . '</h1><p>' . t($msg) . '</p><p><a class="btn dark" href="/">' . t('home') . '</a></p></div>');
    exit;
}

$MAT = ['bois', 'metal', 'plastique', 'tissu', 'verre', 'carton', 'autre'];
function mimg($m) {
    $s = preg_replace('/[^a-z]/', '', strtolower((string)$m));
    return '<img class="mat" src="/img/materiaux/' . e($s ?: 'autre') . '.jpg" alt="" onerror="this.style.display=\'none\'">';
}
function badge($s) { return '<span class="badge b-' . e($s) . '">' . t('st_' . $s) . '</span>'; }
function opts($list, $sel, $prefix = '') {
    $o = '';
    foreach ($list as $v) $o .= '<option value="' . e($v) . '"' . ((string)$sel === (string)$v ? ' selected' : '') . '>' . ($prefix === '*' ? t($v) : ($prefix ? t($prefix . $v) : e($v))) . '</option>';
    return $o;
}
function hid($k, $v) { return '<input type="hidden" name="' . e($k) . '" value="' . e($v) . '">'; }
function btnform($action, $fields, $label, $cls = '', $confirm = '') {
    $h = '<form method="post" action="' . e($action) . '" class="inline"' . ($confirm ? ' onsubmit="return confirm(\'' . e(addslashes(tr($confirm))) . '\')"' : '') . '>';
    foreach ($fields as $k => $v) $h .= hid($k, $v);
    return $h . '<button class="' . e($cls) . '">' . t($label) . '</button></form>';
}
function table($heads, $rows) {
    if (!$rows) return '<p class="muted">' . t('none') . '</p>';
    $h = '<div class="tablewrap"><table><tr>';
    foreach ($heads as $x) $h .= '<th>' . t($x) . '</th>';
    $h .= '</tr>';
    foreach ($rows as $r) { $h .= '<tr>'; foreach ($r as $c) $h .= '<td>' . $c . '</td>'; $h .= '</tr>'; }
    return $h . '</table></div>';
}
function page($title, $body) { return '<h1>' . t($title) . '</h1>' . $body; }

function nav_links() {
    $r = role();
    $L = [];
    if ($GLOBALS['APP_MODE'] === 'admin') {
        return [['/admin', 'dashboard'], ['/admin/utilisateurs', 'users'], ['/admin/annonces', 'ads'], ['/admin/depots', 'admin_deposits'], ['/admin/conteneurs', 'containers'],
            ['/admin/codes', 'codes'], ['/admin/activites', 'admin_activities'], ['/admin/catalogue', 'catalog'], ['/planning', 'planning'], ['/admin/contrats', 'contracts'],
            ['/admin/finance', 'finance'], ['/admin/documents', 'documents'], ['/admin/notifications', 'notifications'], ['/admin/communaute', 'community'],
            ['/forum', 'forum'], ['/admin/traductions', 'translations']];
    }
    return [['/annonces', 'ads']];
}

function layout($body) {
    global $lang, $T, $APP_MODE;
    [, $langs] = api('GET', '/api/langues');
    $dash = logged() ? dash() : [];
    $unread = (int)($dash['unread'] ?? 0);
    $csrf = csrf();
    $flash = '';
    foreach ($_SESSION['flash'] ?? [] as $f) $flash .= '<div class="flash ' . ($f[0] === 'ok' ? 'f-ok' : 'f-err') . '">' . e($f[1]) . '</div>';
    unset($_SESSION['flash']);

    $nav = '';
    foreach (nav_links() as $l) $nav .= '<a href="' . $l[0] . '">' . t($l[1]) . '</a>';
    if (logged()) {
        if ($APP_MODE === 'site') $nav .= '<a href="/espace">' . t('space') . '</a>';
        $nav .= '<a href="/notifications">' . t('notifications') . ($unread ? ' <span class="pill">' . $unread . '</span>' : '') . '</a><a href="/profil">' . t('profile') . '</a><a href="/logout">' . t('logout') . '</a>';
    } else $nav .= '<a href="/login">' . t('login') . '</a><a href="/inscription">' . t('register') . '</a>';
    $lg = '';
    foreach ($langs ?: [] as $l) $lg .= '<a href="?lang=' . e($l['lang']) . '">' . strtoupper(e($l['lang'])) . '</a> ';

    // Notifications push (OneSignal) : activées seulement si un app_id est configuré
    $push = '';
    if (logged()) {
        if (!isset($_SESSION['push']) || $_SESSION['push'][0] < time() - 300) { [, $pc] = api('GET', '/api/push/config'); $_SESSION['push'] = [time(), $pc['app_id'] ?? '']; }
        if ($_SESSION['push'][1] !== '') $push = '<script src="https://cdn.onesignal.com/sdks/web/v16/OneSignalSDK.page.js" defer></script><script>window.OneSignalDeferred=window.OneSignalDeferred||[];OneSignalDeferred.push(async function(O){await O.init({appId:' . json_encode($_SESSION['push'][1]) . '});O.login(' . json_encode((string)($_SESSION['uid'] ?? '')) . ');});</script>';
    }
    $tuto = (logged() && $APP_MODE === 'site' && isset($dash['tutoriel_vu']) && !$dash['tutoriel_vu'] && role() !== 'admin') ? tutorial() : '';
    $bo = $APP_MODE === 'admin' ? ' <span class="bo">' . t('admin') . '</span>' : '';

    $html = '<!doctype html><html lang="' . e($lang) . '"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>UpcycleConnect</title><style>' . css() . '</style></head><body class="' . $APP_MODE . '">
<header><a class="brand" href="/"><img src="/logo.jpg" alt="">UpcycleConnect' . $bo . '</a><nav>' . $nav . '</nav><span class="langs">' . $lg . '</span></header>
<main>' . $flash . $body . '</main><footer>UpcycleConnect · ' . t('footer') . '</footer>' . $tuto . $push . '</body></html>';
    // jeton CSRF injecté dans tous les formulaires POST
    $html = preg_replace('/(<form\b[^>]*method=["\']post["\'][^>]*>)/i', '$1<input type="hidden" name="_csrf" value="' . $csrf . '">', $html);
    echo $html;
}

function css() {
    return '@font-face{font-family:"DM Sans";font-weight:400;src:url("/fonts/dm-sans-latin-400-normal.woff2") format("woff2")}
@font-face{font-family:"DM Sans";font-weight:700;src:url("/fonts/dm-sans-latin-700-normal.woff2") format("woff2")}
@font-face{font-family:"Bricolage Grotesque";font-weight:700;src:url("/fonts/bricolage-grotesque-latin-700-normal.woff2") format("woff2")}
:root{--forest:#123B28;--green:#1F7A4D;--mint:#E6F1E8;--cream:#F7F8F3;--ink:#18231C;--muted:#56655B;--line:#DCE5DD;--red:#b71c1c}
*{box-sizing:border-box}body{font-family:"DM Sans",system-ui,sans-serif;margin:0;color:var(--ink);background:var(--cream);min-height:100vh;display:flex;flex-direction:column}
body.admin{--forest:#1d2b3a;--green:#2c6e91;--mint:#e4eef4}
h1,h2,h3{font-family:"Bricolage Grotesque","DM Sans",sans-serif;letter-spacing:-.02em}
header{background:var(--forest);padding:10px 24px;display:flex;gap:16px;align-items:center;flex-wrap:wrap}
header nav{display:flex;gap:14px;flex-wrap:wrap;flex:1;justify-content:flex-end}
header a{color:#fff;text-decoration:none;font-weight:500;font-size:.95em}header a:hover{text-decoration:underline}
.brand{display:flex;align-items:center;gap:10px;font-family:"Bricolage Grotesque",sans-serif;font-size:1.25em!important;font-weight:700!important}
.brand img{width:34px;height:34px;border-radius:8px}.bo{font-size:.6em;background:#fff;color:var(--forest);border-radius:6px;padding:2px 8px;font-family:"DM Sans",sans-serif}
.pill{background:#e53935;color:#fff;border-radius:10px;padding:0 7px;font-size:.8em}.langs{color:#fff}
main{max-width:1000px;width:100%;margin:28px auto;padding:0 16px;flex:1}body.admin main{max-width:1180px}footer{text-align:center;color:var(--muted);padding:18px;font-size:.85em}
a{color:var(--green)}.card{background:#fff;border:1px solid var(--line);border-radius:14px;padding:16px 20px;margin:12px 0}.card h3{margin:0 0 6px}.center{text-align:center}
.grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(210px,1fr));gap:14px;margin:14px 0}.grid .card{margin:0}
.stat b{display:block;font-size:2em;color:var(--green)}.tile{font-weight:700;text-decoration:none;background:var(--mint);color:var(--ink);display:block}.tile:hover{outline:2px solid var(--green)}
.tile small{display:block;font-weight:400;margin-top:4px}
.hero{background:var(--forest);color:#fff;border-radius:18px;padding:44px 32px;margin-bottom:28px}.hero h1{font-size:2.3em;margin:0 0 8px}.hero p{opacity:.88;margin:0 0 18px}
.mat{width:100%;max-height:180px;object-fit:cover;border-radius:10px;margin-bottom:8px}
.btn,button.btn{display:inline-block;background:#fff;color:var(--forest);padding:10px 18px;border-radius:8px;font-weight:700;text-decoration:none;border:0;cursor:pointer}.btn.alt{background:transparent;color:#fff;border:1px solid #fff}.btn.dark{background:var(--green);color:#fff}
.muted,small{color:var(--muted)}.ok{color:var(--green)}.err{color:var(--red)}
input,select,textarea,button{padding:10px;margin:4px 0;font:inherit;border:1px solid var(--line);border-radius:8px;max-width:100%}
form.col{display:flex;flex-direction:column;max-width:460px}form.inline{display:inline}form.row{display:flex;gap:8px;flex-wrap:wrap;align-items:center}
button{background:var(--green);color:#fff;border:0;cursor:pointer;font-weight:700}button.red,.red{background:var(--red)}button.grey{background:#6b7a70}textarea{min-height:90px}
.flash{padding:12px 16px;border-radius:10px;margin-bottom:14px;font-weight:500}.f-ok{background:#e3f4e6;color:#1b5e20}.f-err{background:#fde7e7;color:var(--red)}
.tablewrap{overflow-x:auto}table{border-collapse:collapse;width:100%;background:#fff;border:1px solid var(--line);border-radius:10px}th,td{padding:8px 10px;border-bottom:1px solid var(--line);text-align:left;vertical-align:top;font-size:.93em}th{background:var(--mint)}
.badge{display:inline-block;padding:2px 9px;border-radius:12px;font-size:.8em;font-weight:700;background:#eee}.b-validee,.b-valide,.b-actif,.b-paye,.b-termine,.b-recupere{background:#d8f0dc;color:#1b5e20}.b-en_attente,.b-brouillon,.b-depose,.b-en_cours{background:#fff3cd;color:#7a5b00}.b-refusee,.b-refuse,.b-echoue{background:#fde7e7;color:var(--red)}.b-vendue{background:#dde6f5;color:#1a3b7a}
.codes{font-family:ui-monospace,monospace;font-size:1.1em;background:var(--mint);padding:3px 8px;border-radius:6px}
.bars span{display:inline-block;height:14px;background:var(--green);border-radius:3px;vertical-align:middle}
.tuto{position:fixed;inset:0;background:rgba(10,25,18,.78);z-index:50;display:flex;align-items:center;justify-content:center}.tuto .box{background:#fff;border-radius:16px;padding:28px;max-width:440px;width:92%}
.tuto .step{display:none}.tuto .step.on{display:block}.tuto .dots{color:var(--muted);font-size:.85em}
@media(max-width:640px){header{padding:10px 14px}.hero{padding:28px 20px}.hero h1{font-size:1.7em}}';
}

// Tutoriel de première connexion : fenêtre bloquante, 1 étape par bloc, marqué « vu » à la fin ou en le passant
function tutorial() {
    $steps = ['tuto_1', 'tuto_2', 'tuto_3_' . role(), 'tuto_4'];
    $h = '<div class="tuto" id="tuto"><div class="box">';
    foreach ($steps as $i => $k) $h .= '<div class="step' . ($i === 0 ? ' on' : '') . '"><h2>' . t($k . '_t') . '</h2><p>' . t($k) . '</p></div>';
    $h .= '<p class="dots" id="tdots"></p><p><button type="button" id="tnext">' . t('next') . '</button> <button type="button" class="grey" id="tskip">' . t('skip') . '</button></p></div></div>
<script>(function(){var s=document.querySelectorAll("#tuto .step"),i=0,n=s.length,tok=' . json_encode(csrf()) . ';
function dots(){document.getElementById("tdots").textContent=(i+1)+" / "+n;document.getElementById("tnext").textContent=(i==n-1)?' . json_encode(tr('finish')) . ':' . json_encode(tr('next')) . '}
function done(){fetch("/tutoriel/vu",{method:"POST",headers:{"X-CSRF":tok}}).finally(function(){document.getElementById("tuto").remove()})}
document.getElementById("tnext").onclick=function(){if(i==n-1)return done();s[i].classList.remove("on");i++;s[i].classList.add("on");dots()};
document.getElementById("tskip").onclick=done;dots();})();</script>';
    return $h;
}
