<?php
function page_admin() {
    [, $v] = api('GET', '/api/admin/validations'); $d = dash();
    $h = '<h1>' . t('dashboard') . ' — ' . e($d['name'] ?: ($d['email'] ?? '')) . '</h1><h2>' . t('to_validate') . '</h2><div class="grid">';
    foreach ([['annonces', '/admin/annonces', 'ads'], ['depots', '/admin/depots', 'admin_deposits'], ['activites', '/admin/activites', 'admin_activities'], ['contrats', '/admin/contrats', 'contracts']] as $x)
        $h .= '<a class="card tile" href="' . $x[1] . '"><div class="stat"><b>' . (int)($v[$x[0]] ?? 0) . '</b></div>' . t($x[2]) . '</a>';
    $h .= '</div><h2>' . t('overview') . '</h2><div class="grid">';
    foreach ($d['stats'] ?? [] as $s) if ($s['key'] === 'stat_users') $h .= '<div class="card stat"><b>' . (int)$s['value'] . '</b>' . t($s['key']) . '</div>';
    layout($h . '</div>');
}

function page_adm_annonces() {
    [, $p] = api('GET', '/api/admin/annonces'); [, $all] = api('GET', '/api/admin/annonces/toutes');
    $h = '<h1>' . t('ads') . '</h1><h2>' . t('to_validate') . '</h2>';
    foreach ($p ?: [] as $a) $h .= '<div class="card">' . mimg($a['materiau']) . '<h3><a href="/annonce?id=' . (int)$a['id'] . '">' . e($a['titre']) . '</a></h3><p>' . e($a['description']) . '</p><small>' . e($a['email']) . ' · ' . t('mat_' . $a['materiau']) . ' · ' . e($a['ville']) . '</small><br>'
        . btnform('/admin/annonce', ['id' => $a['id'], 'action' => 'valider'], 'validate') . ' ' . btnform('/admin/annonce', ['id' => $a['id'], 'action' => 'refuser'], 'reject', 'red') . '</div>';
    if (!$p) $h .= '<p class="muted">' . t('none') . '</p>';
    $rows = [];
    foreach ($all ?: [] as $a) $rows[] = [(int)$a['id'], '<a href="/annonce?id=' . (int)$a['id'] . '">' . e($a['titre']) . '</a>', e($a['email']), $a['type'] === 'don' ? t('donation') : money($a['prix']), badge($a['statut']), btnform('/annonce/supprimer', ['id' => $a['id']], 'delete', 'red', 'confirm_delete')];
    layout($h . '<h2>' . t('all_ads') . '</h2>' . table(['id', 'title', 'email', 'price', 'status', 'actions'], $rows));
}
function do_adm_annonce() { act('POST', '/api/admin/annonces/' . pid() . '/' . (($_POST['action'] ?? '') === 'refuser' ? 'refuser' : 'valider'), null, 'saved', '/admin/annonces'); }

function page_adm_depots() {
    [, $l] = api('GET', '/api/admin/depots'); $rows = [];
    foreach ($l ?: [] as $d) $rows[] = [e($d['objet']), e($d['description']), e($d['conteneur']), e($d['email']), btnform('/admin/depot', ['id' => $d['id'], 'action' => 'valider'], 'validate') . ' ' . btnform('/admin/depot', ['id' => $d['id'], 'action' => 'refuser'], 'reject', 'red')];
    layout(page('admin_deposits', table(['object', 'desc', 'container', 'email', 'actions'], $rows)));
}
function do_adm_depot() { act('POST', '/api/admin/depots/' . pid() . '/' . (($_POST['action'] ?? '') === 'refuser' ? 'refuser' : 'valider'), null, 'saved', '/admin/depots'); }

function page_adm_conteneurs() {
    if (posted()) {
        $p = ['nom' => $_POST['nom'] ?? '', 'adresse' => $_POST['adresse'] ?? '', 'capacite' => (int)($_POST['capacite'] ?? 0), 'actif' => isset($_POST['actif'])];
        if (isset($_POST['id'])) act('PUT', '/api/admin/conteneurs/' . pid(), $p, 'saved', '/admin/conteneurs');
        act('POST', '/api/admin/conteneurs', $p, 'saved', '/admin/conteneurs');
    }
    [, $l] = api('GET', '/api/admin/conteneurs'); $rows = [];
    foreach ($l ?: [] as $c) $rows[] = ['<form method="post" class="row">' . hid('id', $c['id']) . '<input name="nom" value="' . e($c['nom']) . '" required><input name="adresse" value="' . e($c['adresse']) . '"><input name="capacite" type="number" min="1" value="' . (int)$c['capacite'] . '" style="width:80px"><label><input type="checkbox" name="actif"' . ($c['actif'] ? ' checked' : '') . '> ' . t('active') . '</label><button>' . t('save') . '</button></form>',
        (int)$c['occupes'] . '/' . (int)$c['capacite'], btnform('/admin/conteneur/supprimer', ['id' => $c['id']], 'delete', 'red', 'confirm_delete')];
    layout('<h1>' . t('containers') . '</h1><form method="post" class="row card"><input name="nom" placeholder="' . t('name') . '" required><input name="adresse" placeholder="' . t('address') . '"><input name="capacite" type="number" min="1" value="20"><button>' . t('create') . '</button></form>' . table(['containers', 'occupancy', 'actions'], $rows));
}
function page_adm_codes() {
    [, $l] = api('GET', '/api/admin/codes'); $rows = [];
    foreach ($l ?: [] as $d) $rows[] = [(int)$d['id'], e($d['objet']), e($d['email']), e($d['conteneur']), '<span class="codes">' . e($d['code_ouverture']) . '</span>', '<span class="codes">' . e($d['code_barre']) . '</span>', badge($d['statut']),
        in_array($d['statut'], ['valide', 'depose']) ? btnform('/admin/code/regenerer', ['id' => $d['id']], 'regenerate', 'grey', 'confirm_regen') : ''];
    layout(page('codes', table(['id', 'object', 'email', 'container', 'open_code', 'barcode', 'status', 'actions'], $rows)));
}

function page_adm_activites() {
    [, $l] = api('GET', '/api/admin/activites'); $out = '<h1>' . t('admin_activities') . '</h1>';
    foreach ($l ?: [] as $a) $out .= str_replace('</small>', '</small><br>' . btnform('/admin/activite', ['id' => $a['id'], 'action' => 'valider'], 'validate') . ' ' . btnform('/admin/activite', ['id' => $a['id'], 'action' => 'refuser'], 'reject', 'red'), act_card($a, 'review'));
    layout($out . ($l ? '' : '<p class="muted">' . t('none') . '</p>'));
}
function do_adm_activite() { act('POST', '/api/admin/activites/' . pid() . '/' . (($_POST['action'] ?? '') === 'refuser' ? 'refuser' : 'valider'), null, 'saved', '/admin/activites'); }

function page_adm_catalogue() {
    if (posted()) {
        if (isset($_POST['id'])) act('PUT', '/api/admin/catalogue/' . pid(), act_payload(), 'saved', '/admin/catalogue');
        act('POST', '/api/activites', act_payload(), 'saved', '/admin/catalogue');
    }
    [, $l] = api('GET', '/api/admin/catalogue'); $rows = [];
    foreach ($l ?: [] as $a) $rows[] = [e($a['titre']), t($a['type']), dt($a['debut']), e(trim($a['animateur'])), (int)$a['inscrits'] . '/' . (int)$a['places'], badge($a['statut']),
        '<a href="/admin/activite?id=' . (int)$a['id'] . '">' . t('edit') . '</a> · <a href="/salarie/inscrits?id=' . (int)$a['id'] . '">' . t('enrolled_list') . '</a> ' . btnform('/admin/catalogue/supprimer', ['id' => $a['id']], 'delete', 'red', 'confirm_delete')];
    $f = str_replace('/salarie/activites', '/admin/catalogue', act_form());
    layout('<h1>' . t('catalog') . '</h1>' . $f . table(['title', 'type', 'date', 'animator', 'places', 'status', 'actions'], $rows));
}
function page_adm_activite_edit() {
    [, $l] = api('GET', '/api/admin/catalogue'); $a = null;
    foreach ($l ?: [] as $x) if ((int)$x['id'] === (int)($_GET['id'] ?? 0)) $a = $x;
    if (!$a) error_page(404);
    layout(str_replace('/salarie/activites', '/admin/catalogue', act_form($a)));
}

function page_adm_users() {
    if (posted()) {
        $p = ['email' => $_POST['email'] ?? '', 'role' => $_POST['role'] ?? '', 'prenom' => $_POST['prenom'] ?? '', 'nom' => $_POST['nom'] ?? '', 'password' => $_POST['password'] ?? ''];
        if (isset($_POST['id'])) { $p['actif'] = isset($_POST['actif']); act('PUT', '/api/admin/users/' . pid(), $p, 'saved', '/admin/utilisateurs'); }
        act('POST', '/api/admin/users', $p, 'user_created', '/admin/utilisateurs');
    }
    $R = ['particulier', 'professionnel', 'salarie', 'admin'];
    $q = ['role' => $_GET['role'] ?? '', 'q' => $_GET['q'] ?? ''];
    [, $l] = api('GET', '/api/admin/users?' . http_build_query($q)); $rows = [];
    foreach ($l ?: [] as $u) $rows[] = [(int)$u['id'], '<form method="post" class="row">' . hid('id', $u['id']) . '<input name="prenom" value="' . e($u['prenom']) . '" placeholder="' . t('firstname') . '" style="width:110px"><input name="nom" value="' . e($u['nom']) . '" placeholder="' . t('lastname') . '" style="width:110px"><input name="email" value="' . e($u['email']) . '" type="email" required><select name="role">' . opts($R, $u['role'], 'role_') . '</select><input name="password" type="password" placeholder="' . t('new_password') . '" style="width:130px"><label><input type="checkbox" name="actif"' . ($u['actif'] ? ' checked' : '') . '> ' . t('active') . '</label><button>' . t('save') . '</button></form>',
        btnform('/admin/utilisateur/supprimer', ['id' => $u['id']], 'delete', 'red', 'confirm_delete')];
    layout('<h1>' . t('users') . '</h1><form method="post" class="row card"><b>' . t('create_account') . '</b><input name="prenom" placeholder="' . t('firstname') . '"><input name="nom" placeholder="' . t('lastname') . '"><input name="email" type="email" placeholder="Email" required><input name="password" type="password" minlength="6" placeholder="' . t('password') . '" required><select name="role">' . opts($R, 'salarie', 'role_') . '</select><button>' . t('create') . '</button></form>'
        . '<form class="row"><input name="q" value="' . e($q['q']) . '" placeholder="' . t('search_ph') . '"><select name="role"><option value="">' . t('all_roles') . '</option>' . opts($R, $q['role'], 'role_') . '</select><button>' . t('search') . '</button></form>' . table(['id', 'account', 'actions'], $rows));
}

function page_adm_contrats() {
    if (posted()) act('POST', '/api/admin/contrats', ['user_id' => (int)($_POST['user_id'] ?? 0), 'type' => $_POST['type'] ?? '', 'titre' => $_POST['titre'] ?? '', 'montant' => (float)($_POST['montant'] ?? 0), 'debut' => $_POST['debut'] ?? '', 'fin' => $_POST['fin'] ?? ''], 'saved', '/admin/contrats');
    [, $l] = api('GET', '/api/admin/contrats'); [, $pros] = api('GET', '/api/admin/users?role=professionnel'); $rows = [];
    foreach ($l ?: [] as $c) {
        $a = '';
        if ($c['statut'] === 'brouillon') $a = btnform('/admin/contrat', ['id' => $c['id'], 'action' => 'activer'], 'activate') . ' ' . btnform('/admin/contrat', ['id' => $c['id'], 'action' => 'refuser'], 'reject', 'red', 'confirm_delete');
        if ($c['statut'] === 'actif') $a = btnform('/admin/contrat', ['id' => $c['id'], 'action' => 'terminer'], 'finish', 'grey');
        $rows[] = [(int)$c['id'], e($c['email']), t('ct_' . $c['type']), e($c['titre']), e($c['debut']) . ' → ' . e($c['fin']), money($c['montant']), badge($c['statut']), $c['paye'] ? badge('paye') : '', $a];
    }
    $po = ''; foreach ($pros ?: [] as $p) $po .= '<option value="' . (int)$p['id'] . '">' . e($p['email']) . '</option>';
    layout('<h1>' . t('contracts') . '</h1><form method="post" class="row card"><select name="user_id">' . $po . '</select><select name="type">' . opts(['abonnement', 'publicite', 'partenariat'], 'publicite', 'ct_') . '</select><input name="titre" placeholder="' . t('title') . '" required><input name="montant" type="number" step="0.01" min="0" placeholder="' . t('amount') . '" required><input name="debut" type="date" required><input name="fin" type="date" required><button>' . t('create') . '</button></form>'
        . table(['id', 'email', 'type', 'title', 'period', 'amount', 'status', 'payment', 'actions'], $rows));
}
function do_adm_contrat() { act('POST', '/api/admin/contrats/' . pid() . '/' . preg_replace('/[^a-z]/', '', $_POST['action'] ?? ''), null, 'saved', '/admin/contrats'); }

function page_adm_finance() {
    if (posted()) act('POST', '/api/admin/charges', ['libelle' => $_POST['libelle'] ?? '', 'categorie' => $_POST['categorie'] ?? '', 'montant' => (float)($_POST['montant'] ?? 0), 'date' => $_POST['date'] ?? ''], 'saved', '/admin/finance');
    [, $f] = api('GET', '/api/admin/finance'); [, $ch] = api('GET', '/api/admin/charges'); [, $tr] = api('GET', '/api/admin/transactions');
    $h = '<h1>' . t('finance') . '</h1><div class="grid">';
    foreach ([['chiffre_affaires', 'revenue'], ['commissions', 'commissions'], ['a_reverser', 'to_pay_sellers'], ['charges', 'expenses'], ['resultat', 'result']] as $x) $h .= '<div class="card stat"><b>' . money($f[$x[0]] ?? 0) . '</b>' . t($x[1]) . '</div>';
    $h .= '</div><p class="muted">' . t('finance_help') . '</p><h2>' . t('by_month') . '</h2>';
    $max = 1; foreach ($f['par_mois'] ?? [] as $m) $max = max($max, (float)$m['revenu']);
    foreach (array_reverse($f['par_mois'] ?? []) as $m) $h .= '<div class="bars">' . e($m['mois']) . ' <span style="width:' . round(260 * (float)$m['revenu'] / $max) . 'px"></span> ' . money($m['revenu']) . '</div>';
    $rows = []; foreach ($f['par_type'] ?? [] as $x) $rows[] = [t('tt_' . $x['type']), (int)$x['nb'], money($x['montant']), money($x['revenu'])];
    $h .= '<h2>' . t('by_type') . '</h2>' . table(['type', 'count', 'amount', 'revenue'], $rows);
    $rows = []; foreach ($ch ?: [] as $c) $rows[] = [e($c['date_charge']), e($c['libelle']), e($c['categorie']), money($c['montant']), btnform('/admin/charge/supprimer', ['id' => $c['id']], 'delete', 'red', 'confirm_delete')];
    $h .= '<h2>' . t('expenses') . '</h2><form method="post" class="row card"><input name="libelle" placeholder="' . t('label') . '" required><input name="categorie" placeholder="' . t('category') . '"><input name="montant" type="number" step="0.01" min="0.01" placeholder="' . t('amount') . '" required><input name="date" type="date" value="' . date('Y-m-d') . '"><button>' . t('add') . '</button></form>' . table(['date', 'label', 'category', 'amount', 'actions'], $rows);
    $rows = []; foreach ($tr ?: [] as $x) $rows[] = [(int)$x['id'], e($x['email']), t('tt_' . $x['type']), money($x['montant']), money($x['commission']), badge($x['statut']), dt($x['created'])];
    layout($h . '<h2>' . t('transactions') . '</h2>' . table(['id', 'email', 'type', 'amount', 'commission', 'status', 'date'], $rows));
}

function page_adm_documents() {
    [, $l] = api('GET', '/api/admin/documents'); $rows = [];
    foreach ($l ?: [] as $d) $rows[] = [t('doc_' . $d['type']), e($d['nom']), e($d['email']), dt($d['created']), '<a href="/documents/pdf?id=' . (int)$d['id'] . '" target="_blank">PDF</a>'];
    layout(page('documents', table(['type', 'name', 'email', 'date', 'download'], $rows)));
}

function page_adm_notifications() {
    if (posted()) {
        [$c, $r] = api('POST', '/api/admin/notifications', ['cible' => $_POST['cible'] ?? '', 'titre' => $_POST['titre'] ?? '', 'message' => $_POST['message'] ?? '', 'user_id' => (int)($_POST['user_id'] ?? 0)]);
        if ($c === 200) flash('ok', tr('sent_to') . ' ' . (int)$r['destinataires']); else flash('err', api_err($c, $r));
        redirect('/admin/notifications');
    }
    [, $l] = api('GET', '/api/admin/notifications'); $rows = [];
    foreach ($l ?: [] as $n) $rows[] = [dt($n['created']), e($n['email']), e($n['titre']), e($n['message'])];
    layout('<h1>' . t('notifications') . '</h1><form method="post" class="col card"><select name="cible">' . opts(['tous_clients', 'particulier', 'professionnel', 'salarie', 'utilisateur'], 'tous_clients', 'target_') . '</select><input name="user_id" type="number" placeholder="' . t('user_id_if') . '"><input name="titre" placeholder="' . t('title') . '" required><textarea name="message" placeholder="' . t('message') . '" required></textarea><button>' . t('send') . '</button></form><h2>' . t('recent') . '</h2>' . table(['date', 'email', 'title', 'message'], $rows));
}

function page_adm_traductions() {
    $lang = preg_replace('/[^a-zA-Z-]/', '', $_GET['lang'] ?? 'en') ?: 'en';
    if (posted()) {
        if (isset($_POST['newlang'])) act('POST', '/api/admin/langues', ['code' => trim($_POST['newlang'])], 'saved', '/admin/traductions?lang=' . urlencode(trim($_POST['newlang'])));
        if (isset($_POST['dellang'])) act('DELETE', '/api/admin/langues/' . rawurlencode($_POST['dellang']), null, 'deleted', '/admin/traductions');
        act('PUT', '/api/admin/traductions/' . rawurlencode($lang), ['k' => $_POST['k'] ?? '', 'v' => $_POST['v'] ?? ''], 'saved', '/admin/traductions?lang=' . urlencode($lang) . '#' . urlencode($_POST['k'] ?? ''));
    }
    [, $langs] = api('GET', '/api/langues'); [, $l] = api('GET', '/api/admin/traductions/' . rawurlencode($lang));
    $h = '<h1>' . t('translations') . '</h1><p class="muted">' . t('translations_help') . '</p><div class="card"><b>' . t('languages') . ' :</b> ';
    foreach ($langs ?: [] as $x) $h .= '<a href="?lang=' . e($x['lang']) . '">' . ($x['lang'] === $lang ? '<b>' . strtoupper(e($x['lang'])) . '</b>' : strtoupper(e($x['lang']))) . '</a> ';
    $h .= '<form method="post" class="row"><input name="newlang" placeholder="' . t('new_language_ph') . '" pattern="[a-z]{2}(-[A-Z]{2})?" required><button>' . t('add_language') . '</button></form>';
    if ($lang !== 'fr') $h .= btnform('/admin/traductions?lang=' . urlencode($lang), ['dellang' => $lang], 'delete_language', 'red', 'confirm_delete');
    $h .= '</div>'; $rows = [];
    foreach ($l ?: [] as $r) $rows[] = ['<a id="' . e($r['k']) . '"></a><code>' . e($r['k']) . '</code>', e($r['fr']), '<form method="post" class="row" action="/admin/traductions?lang=' . e($lang) . '">' . hid('k', $r['k']) . '<input name="v" value="' . e($r['v']) . '" maxlength="500" style="min-width:260px"><button>' . t('save') . '</button></form>'];
    layout($h . table(['key', 'fr', 'translation'], $rows));
}
