<?php
function ad_cards($list) {
    $h = '<div class="grid">';
    foreach ($list ?: [] as $a) {
        $h .= '<div class="card">' . mimg($a['materiau']) . '<h3><a href="/annonce?id=' . (int)$a['id'] . '">' . e($a['titre']) . '</a></h3>'
            . '<p>' . e(mb_strimwidth((string)$a['description'], 0, 110, '…')) . '</p><small>' . t('mat_' . $a['materiau']) . ' · ' . e($a['ville']) . ' · '
            . ($a['type'] === 'don' ? t('donation') : money($a['prix'])) . (!empty($a['etat']) ? ' · ' . t('etat_' . $a['etat']) : '') . '</small></div>';
    }
    return $h . '</div>' . ($list ? '' : '<p class="muted">' . t('none') . '</p>');
}

function page_home() {
    $in = logged();
    $h = '<section class="hero"><h1>' . t('hero_title') . '</h1><p>' . t('hero_sub') . '</p>';
    $h .= $in ? '<p><a class="btn" href="/espace">' . t('space') . '</a> <a class="btn alt" href="/annonces">' . t('ads') . '</a></p>'
              : '<p><a class="btn" href="/login">' . t('login') . '</a> <a class="btn alt" href="/inscription">' . t('register') . '</a></p>';
    $h .= '<form action="/annonces" class="row"><input name="q" placeholder="' . t('search_ph') . '"><button class="btn dark">' . t('search') . '</button></form></section>';
    $h .= '<h2>' . t('spaces_title') . '</h2><div class="grid">'
        . '<a class="card tile" href="' . ($in ? '/espace' : '/inscription?role=particulier') . '"><h3>' . t('sp_user') . '</h3><span class="muted">' . t('sp_user_d') . '</span></a>'
        . '<a class="card tile" href="' . ($in ? '/espace' : '/inscription?role=professionnel') . '"><h3>' . t('sp_pro') . '</h3><span class="muted">' . t('sp_pro_d') . '</span></a>'
        . '<a class="card tile" href="/login"><h3>' . t('sp_staff') . '</h3><span class="muted">' . t('sp_staff_d') . '</span></a></div>';
    [, $last] = api('GET', '/api/annonces');
    $h .= '<h2>' . t('latest_ads') . '</h2>' . ad_cards(array_slice($last ?: [], 0, 6));
    layout($h);
}

function page_annonces() {
    global $MAT;
    $q = array_intersect_key($_GET, array_flip(['q', 'materiau', 'ville', 'type', 'etat', 'projet']));
    [, $list] = api('GET', '/api/annonces?' . http_build_query($q));
    $f = '<form class="row card"><input name="q" placeholder="' . t('search_ph') . '" value="' . e($q['q'] ?? '') . '"><select name="materiau"><option value="">' . t('material') . '</option>' . opts($MAT, $q['materiau'] ?? '', 'mat_') . '</select>'
        . '<input name="ville" placeholder="' . t('city') . '" value="' . e($q['ville'] ?? '') . '"><select name="type"><option value="">' . t('type') . '</option>' . opts(['don', 'vente'], $q['type'] ?? '', 'ty_') . '</select>'
        . '<select name="etat"><option value="">' . t('condition') . '</option>' . opts(['neuf', 'bon', 'reparer'], $q['etat'] ?? '', 'etat_') . '</select>'
        . '<input name="projet" placeholder="' . t('project_ph') . '" value="' . e($q['projet'] ?? '') . '"><button>' . t('search') . '</button></form>';
    layout(page('ads', $f . ad_cards($list)));
}

function page_annonce() {
    $id = (int)($_GET['id'] ?? 0);
    [$c, $a] = api('GET', '/api/annonces/' . $id);
    if ($c !== 200) error_page(404);
    $h = '<div class="card">' . mimg($a['materiau']) . '<h1>' . e($a['titre']) . ' ' . badge($a['statut']) . '</h1><p>' . nl2br(e($a['description'])) . '</p><p>'
        . '<b>' . t('material') . ' :</b> ' . t('mat_' . $a['materiau']) . '<br><b>' . t('city') . ' :</b> ' . e($a['ville']) . '<br><b>' . t('condition') . ' :</b> ' . t('etat_' . ($a['etat'] ?: 'bon'))
        . ($a['projet_potentiel'] ? '<br><b>' . t('project_potential') . ' :</b> ' . e($a['projet_potentiel']) : '') . '<br><b>' . t('price') . ' :</b> ' . ($a['type'] === 'don' ? t('donation') : money($a['prix'])) . '</p>';
    if ($a['statut'] === 'validee' && $a['type'] === 'vente' && role() === 'professionnel' && empty($a['mine'])) $h .= btnform('/acheter', ['id' => $a['id']], 'buy');
    if (!empty($a['mine']) && $a['statut'] !== 'vendue') $h .= '<a class="btn dark" href="/annonce/modifier?id=' . $id . '">' . t('edit') . '</a> ' . btnform('/annonce/supprimer', ['id' => $id], 'delete', 'red', 'confirm_delete');
    layout($h . '</div><p><a href="/annonces">← ' . t('ads') . '</a></p>');
}

function page_login() {
    global $APP_MODE;
    if (logged()) redirect($APP_MODE === 'admin' ? '/admin' : '/espace');
    if ($_SERVER['REQUEST_METHOD'] === 'POST') {
        [$c, $r] = api('POST', '/api/login', ['email' => $_POST['email'] ?? '', 'password' => $_POST['password'] ?? '']);
        if ($c === 200) {
            $isAdmin = $r['role'] === 'admin';
            if ($isAdmin !== ($APP_MODE === 'admin')) { // chaque application n'accepte que ses profils
                $bo = getenv('BACKOFFICE_URL') ?: 'http://localhost:8001';
                flash('err', $isAdmin ? tr('use_backoffice') . ' ' . $bo : tr('not_admin'));
                api('POST', '/api/logout', null, $r['token']);
                redirect('/login');
            }
            session_regenerate_id(true);
            $_SESSION['token'] = $r['token']; $_SESSION['role'] = $r['role']; $_SESSION['uid'] = $r['id'];
            redirect($APP_MODE === 'admin' ? '/admin' : '/espace');
        }
        flash('err', tr('err_bad_credentials'));
        redirect('/login');
    }
    $h = '<h1>' . t($APP_MODE === 'admin' ? 'admin_login' : 'login') . '</h1><form method="post" class="col card"><input name="email" type="email" placeholder="Email" required><input name="password" type="password" placeholder="' . t('password') . '" required><button>' . t('login') . '</button></form>';
    if ($APP_MODE === 'site') $h .= '<p>' . t('no_account') . ' <a href="/inscription">' . t('register') . '</a></p><p class="muted">' . t('staff_note') . '</p>';
    layout($h);
}

function page_inscription() {
    if (logged()) redirect('/espace');
    if ($_SERVER['REQUEST_METHOD'] === 'POST') {
        [$c, $r] = api('POST', '/api/register', ['email' => $_POST['email'] ?? '', 'password' => $_POST['password'] ?? '', 'role' => $_POST['role'] ?? '', 'prenom' => $_POST['prenom'] ?? '', 'nom' => $_POST['nom'] ?? '']);
        if ($c === 201) { flash('ok', tr('registered')); redirect('/login'); }
        flash('err', api_err($c, $r)); redirect('/inscription');
    }
    $sel = ($_GET['role'] ?? '') === 'professionnel' ? 'professionnel' : 'particulier';
    $h = '<h1>' . t('register') . '</h1><form method="post" class="col card"><label><input type="radio" name="role" value="particulier"' . ($sel === 'particulier' ? ' checked' : '') . '> <b>' . t('sp_user') . '</b><br><small>' . t('sp_user_d') . '</small></label>'
        . '<label><input type="radio" name="role" value="professionnel"' . ($sel === 'professionnel' ? ' checked' : '') . '> <b>' . t('sp_pro') . '</b><br><small>' . t('sp_pro_d') . '</small></label>'
        . '<input name="prenom" placeholder="' . t('firstname') . '" required><input name="nom" placeholder="' . t('lastname') . '" required><input name="email" type="email" placeholder="Email" required>'
        . '<input name="password" type="password" minlength="6" placeholder="' . t('password') . ' (6+)" required><button>' . t('register') . '</button></form><p>' . t('have_account') . ' <a href="/login">' . t('login') . '</a></p>';
    layout($h);
}

function page_logout() {
    if (logged()) api('POST', '/api/logout');
    session_destroy();
    session_start();
    flash('ok', tr('logged_out'));
    redirect('/');
}

function page_pay_ok() {
    $demo = isset($_GET['demo']);
    layout('<div class="card center"><h1>✔ ' . t('payment_ok') . '</h1>' . ($demo ? '<p class="muted">' . t('demo_note') . '</p>' : '') . '<p>' . t('invoice_sent') . '</p><p><a class="btn dark" href="/documents">' . t('documents') . '</a> <a class="btn dark" href="/espace">' . t('space') . '</a></p></div>');
}
function page_pay_cancel() { layout('<div class="card center"><h1>' . t('payment_cancel') . '</h1><p><a class="btn dark" href="/annonces">' . t('ads') . '</a></p></div>'); }

// Stripe appelle cette adresse : le corps brut et la signature sont transmis tels quels à l'API, qui vérifie la signature
function page_webhook() {
    $ch = curl_init((getenv('API_URL') ?: 'http://api:8080') . '/api/stripe/webhook');
    curl_setopt_array($ch, [CURLOPT_RETURNTRANSFER => true, CURLOPT_POST => true, CURLOPT_POSTFIELDS => file_get_contents('php://input'),
        CURLOPT_HTTPHEADER => ['Content-Type: application/json', 'Stripe-Signature: ' . ($_SERVER['HTTP_STRIPE_SIGNATURE'] ?? '')]]);
    curl_exec($ch); http_response_code((int)curl_getinfo($ch, CURLINFO_HTTP_CODE) ?: 502); exit;
}

function do_buy() {
    [$c, $r] = api('POST', '/api/paiements/checkout', ['type' => 'objet', 'id' => (int)($_POST['id'] ?? 0)]);
    if ($c === 200 && !empty($r['url'])) redirect($r['url']);
    flash('err', api_err($c, $r)); redirect('/annonces');
}
