<?php
function api_raw($path) {
    $ch = curl_init((getenv('API_URL') ?: 'http://api:8080') . $path);
    curl_setopt_array($ch, [CURLOPT_RETURNTRANSFER => true, CURLOPT_HTTPHEADER => ['Authorization: Bearer ' . ($_SESSION['token'] ?? '')], CURLOPT_TIMEOUT => 20]);
    $r = curl_exec($ch); $c = (int)curl_getinfo($ch, CURLINFO_HTTP_CODE); curl_close($ch);
    return [$c, $r];
}
function posted() { return $_SERVER['REQUEST_METHOD'] === 'POST'; }
function pid() { return (int)($_POST['id'] ?? $_GET['id'] ?? 0); }

function page_espace() {
    $d = dash();
    $tiles = [
        'particulier' => [['/deposer', 'post', 'tile_post'], ['/mes-annonces', 'my_ads', 'tile_my_ads'], ['/conteneurs', 'containers', 'tile_containers'], ['/catalogue', 'catalog', 'tile_catalog'], ['/planning', 'planning', 'tile_planning'], ['/projets', 'projects', 'tile_projects'], ['/score', 'score', 'tile_score'], ['/communaute', 'community', 'tile_community']],
        'professionnel' => [['/annonces', 'ads', 'tile_buy'], ['/recuperer', 'retrieve', 'tile_retrieve'], ['/catalogue', 'catalog', 'tile_catalog'], ['/planning', 'planning', 'tile_planning'], ['/projets', 'projects', 'tile_projects'], ['/score', 'score', 'tile_score'], ['/communaute', 'community', 'tile_community'], ['/contrats', 'contracts', 'tile_contracts']],
        'salarie' => [['/salarie/activites', 'my_activities', 'tile_activities'], ['/planning', 'planning', 'tile_planning_s'], ['/salarie/contenus', 'manage_content', 'tile_content'], ['/forum', 'forum', 'tile_moderate']],
    ][role()] ?? [];
    $common = [['/conseils', 'tips', ''], ['/news', 'news', ''], ['/forum', 'forum', ''], ['/notifications', 'notifications', ''], ['/profil', 'profile', '']];
    if (in_array(role(), ['particulier', 'professionnel'])) $common[] = ['/documents', 'documents', ''];
    $h = '<h1>' . t('space') . ' — ' . e($d['name'] ?: ($d['email'] ?? '')) . '</h1><p class="muted">' . t('role_' . role()) . '</p><div class="grid">';
    foreach ($d['stats'] ?? [] as $s) $h .= '<div class="card stat"><b>' . (int)$s['value'] . '</b>' . t($s['key']) . '</div>';
    $h .= '</div><h2>' . t('my_actions') . '</h2><div class="grid">';
    foreach ($tiles as $x) $h .= '<a class="card tile" href="' . $x[0] . '"><h3>' . t($x[1]) . '</h3><small>' . t($x[2]) . '</small></a>';
    $h .= '</div><h2>' . t('more') . '</h2><div class="grid">';
    foreach ($common as $x) $h .= '<a class="card tile" href="' . $x[0] . '"><h3>' . t($x[1]) . '</h3></a>';
    layout($h . '</div>');
}

function page_profil() {
    if (posted()) {
        if (isset($_POST['pw'])) act('POST', '/api/me/password', ['old' => $_POST['old'] ?? '', 'new' => $_POST['new'] ?? ''], 'password_changed', '/profil');
        if (isset($_POST['tuto'])) { api('POST', '/api/tutoriel/reinit'); flash('ok', tr('tuto_reset')); redirect('/espace'); }
        act('PUT', '/api/me', ['email' => $_POST['email'] ?? '', 'prenom' => $_POST['prenom'] ?? '', 'nom' => $_POST['nom'] ?? ''], 'saved', '/profil');
    }
    [, $m] = api('GET', '/api/me');
    $h = '<h1>' . t('profile') . '</h1><p class="muted">' . t('role_' . role()) . '</p><form method="post" class="col card"><h3>' . t('my_info') . '</h3><input name="prenom" value="' . e($m['prenom'] ?? '') . '" placeholder="' . t('firstname') . '"><input name="nom" value="' . e($m['nom'] ?? '') . '" placeholder="' . t('lastname') . '"><input name="email" type="email" value="' . e($m['email'] ?? '') . '" required><button>' . t('save') . '</button></form>'
        . '<form method="post" class="col card"><h3>' . t('change_password') . '</h3><input type="hidden" name="pw" value="1"><input type="password" name="old" placeholder="' . t('old_password') . '" required><input type="password" name="new" minlength="6" placeholder="' . t('new_password') . '" required><button>' . t('save') . '</button></form>';
    if ($GLOBALS['APP_MODE'] === 'site') $h .= '<form method="post" class="card"><input type="hidden" name="tuto" value="1"><button class="grey">' . t('replay_tutorial') . '</button></form>';
    layout($h);
}

function page_tuto_seen() { api('POST', '/api/tutoriel'); http_response_code(204); exit; }

function page_notifications() {
    [, $n] = api('GET', '/api/notifications');
    $h = '<h1>' . t('notifications') . '</h1>';
    foreach ($n ?: [] as $x) $h .= '<div class="card"' . ($x['lue'] ? '' : ' style="border-left:4px solid var(--green)"') . '><b>' . e($x['titre']) . '</b> <small>' . dt($x['created']) . '</small><p>' . e($x['message']) . '</p></div>';
    if (!$n) $h .= '<p class="muted">' . t('none') . '</p>';
    api('POST', '/api/notifications/lues');
    layout($h);
}

function page_documents() {
    [, $d] = api('GET', '/api/documents');
    $rows = [];
    foreach ($d ?: [] as $x) $rows[] = [t('doc_' . $x['type']), e($x['nom']), dt($x['created']), '<a href="/documents/pdf?id=' . (int)$x['id'] . '" target="_blank">PDF</a>'];
    layout(page('documents', table(['type', 'name', 'date', 'download'], $rows)));
}
function page_doc_pdf() {
    [$c, $r] = api_raw('/api/documents/' . (int)($_GET['id'] ?? 0) . '/pdf');
    if ($c !== 200) error_page(404);
    header('Content-Type: application/pdf'); header('Content-Disposition: inline; filename="document.pdf"'); echo $r; exit;
}

// ---------- Annonces (particulier)
function ad_form($a = [], $action = '') {
    global $MAT;
    $v = fn($k) => e($a[$k] ?? '');
    return '<form method="post" action="' . e($action) . '" class="col card">' . (isset($a['id']) ? hid('id', $a['id']) : '') . '<input name="titre" placeholder="' . t('title') . '" value="' . $v('titre') . '" required><textarea name="description" placeholder="' . t('desc') . '">' . $v('description') . '</textarea>'
        . '<select name="materiau">' . opts($MAT, $a['materiau'] ?? 'bois', 'mat_') . '</select><select name="etat">' . opts(['neuf', 'bon', 'reparer'], $a['etat'] ?? 'bon', 'etat_') . '</select>'
        . '<input name="ville" placeholder="' . t('city') . '" value="' . $v('ville') . '" required><input name="projet" placeholder="' . t('project_ph') . '" value="' . $v('projet_potentiel') . '">'
        . '<select name="type">' . opts(['don', 'vente'], $a['type'] ?? 'don', 'ty_') . '</select><input name="prix" type="number" step="0.01" min="0" value="' . e($a['prix'] ?? 0) . '" placeholder="' . t('price') . '"><button>' . t('submit') . '</button></form>';
}
function ad_payload() {
    return ['titre' => $_POST['titre'] ?? '', 'description' => $_POST['description'] ?? '', 'type' => $_POST['type'] ?? 'don', 'materiau' => $_POST['materiau'] ?? '', 'ville' => $_POST['ville'] ?? '',
        'prix' => (float)($_POST['prix'] ?? 0), 'etat' => $_POST['etat'] ?? 'bon', 'projet' => $_POST['projet'] ?? ''];
}
function page_deposer() {
    if (posted()) act('POST', '/api/annonces', ad_payload(), 'pending_msg', '/mes-annonces');
    layout(page('post', ad_form()));
}
function page_mes_annonces() {
    [, $l] = api('GET', '/api/mes-annonces');
    $rows = [];
    foreach ($l ?: [] as $a) $rows[] = ['<a href="/annonce?id=' . (int)$a['id'] . '">' . e($a['titre']) . '</a>', t('mat_' . $a['materiau']), e($a['ville']), $a['type'] === 'don' ? t('donation') : money($a['prix']), badge($a['statut']),
        $a['statut'] === 'vendue' ? '' : '<a href="/annonce/modifier?id=' . (int)$a['id'] . '">' . t('edit') . '</a> ' . btnform('/annonce/supprimer', ['id' => $a['id']], 'delete', 'red', 'confirm_delete')];
    layout(page('my_ads', '<p><a class="btn dark" href="/deposer">' . t('post') . '</a></p>' . table(['title', 'material', 'city', 'price', 'status', 'actions'], $rows)));
}
function page_annonce_modifier() {
    if (posted()) act('PUT', '/api/annonces/' . pid(), ad_payload(), 'pending_msg', '/mes-annonces');
    [$c, $a] = api('GET', '/api/annonces/' . pid());
    if ($c !== 200 || empty($a['mine'])) error_page(404);
    layout(page('edit', '<p class="muted">' . t('edit_revalidate') . '</p>' . ad_form($a)));
}
function do_annonce_delete() { act('DELETE', '/api/annonces/' . pid(), null, 'deleted', role() === 'admin' ? '/admin/annonces' : '/mes-annonces'); }

// ---------- Conteneurs
function page_conteneurs() {
    if (posted()) {
        if (isset($_POST['deposer'])) act('POST', '/api/depots/' . (int)$_POST['deposer'] . '/deposer', null, 'saved', '/conteneurs');
        act('POST', '/api/depots', ['conteneur_id' => (int)($_POST['conteneur_id'] ?? 0), 'objet' => $_POST['objet'] ?? '', 'description' => $_POST['description'] ?? ''], 'deposit_sent', '/conteneurs');
    }
    [, $cs] = api('GET', '/api/conteneurs'); [, $mine] = api('GET', '/api/depots/mine');
    $o = ''; foreach ($cs ?: [] as $c) $o .= '<option value="' . (int)$c['id'] . '">' . e($c['nom']) . ' – ' . e($c['adresse']) . '</option>';
    $h = '<h1>' . t('containers') . '</h1><p class="muted">' . t('containers_help') . '</p><form method="post" class="col card"><h3>' . t('new_deposit') . '</h3><select name="conteneur_id">' . $o . '</select><input name="objet" placeholder="' . t('object') . '" required><textarea name="description" placeholder="' . t('desc') . '"></textarea><button>' . t('request_deposit') . '</button></form><h2>' . t('my_deposits') . '</h2>';
    $rows = [];
    foreach ($mine ?: [] as $d) {
        $codes = $d['code_ouverture'] ? '<span class="codes">' . e($d['code_ouverture']) . '</span>' : '';
        $bar = $d['code_barre'] ? '<span class="codes">' . e($d['code_barre']) . '</span>' : '';
        $act = $d['statut'] === 'valide' ? btnform('/conteneurs', ['deposer' => $d['id']], 'mark_deposited') : '';
        $rows[] = [e($d['objet']), e($d['conteneur']), badge($d['statut']), $codes, $bar, $act];
    }
    layout($h . table(['object', 'container', 'status', 'open_code', 'barcode', 'actions'], $rows));
}
function page_recuperer() {
    if (posted()) act('POST', '/api/depots/recuperer', ['code_barre' => $_POST['code_barre'] ?? ''], 'retrieved', '/recuperer');
    [, $l] = api('GET', '/api/depots/disponibles');
    $rows = []; foreach ($l ?: [] as $d) $rows[] = [e($d['objet']), e($d['description']), e($d['conteneur']), e($d['adresse'])];
    layout('<h1>' . t('retrieve') . '</h1><form method="post" class="row card"><input name="code_barre" placeholder="' . t('barcode') . '" required><button>' . t('retrieve_btn') . '</button></form><h2>' . t('available_items') . '</h2>' . table(['object', 'desc', 'container', 'address'], $rows));
}

// ---------- Catalogue et planning
function act_card($a, $mode) {
    $h = '<div class="card"><h3>' . e($a['titre']) . ' ' . ($mode === 'catalog' ? '' : badge($a['statut'])) . '</h3><small>' . t($a['type']) . ' · ' . dt($a['debut']) . ' · ' . e($a['lieu']) . ' · ' . ((float)$a['prix'] > 0 ? money($a['prix']) : t('free')) . ' · ' . (int)$a['inscrits'] . '/' . (int)$a['places'] . ' ' . t('places')
        . ($a['animateur'] ? ' · ' . e(trim($a['animateur'])) : '') . '</small><p>' . nl2br(e($a['description'])) . '</p>';
    if ($mode === 'catalog' && in_array(role(), ['particulier', 'professionnel'])) {
        if (!empty($a['inscrit'])) $h .= '<b class="ok">✔ ' . t('enrolled') . '</b>';
        elseif ((int)$a['inscrits'] >= (int)$a['places']) $h .= '<b>' . t('full') . '</b>';
        else $h .= btnform('/inscrire', ['id' => $a['id']], (float)$a['prix'] > 0 ? 'enroll_pay' : 'enroll');
    }
    if ($mode === 'planning' && in_array(role(), ['particulier', 'professionnel']) && (float)$a['prix'] == 0) $h .= btnform('/desinscrire', ['id' => $a['id']], 'cancel_enrollment', 'grey', 'confirm_cancel');
    return $h . '</div>';
}
function page_catalogue() {
    [, $l] = api('GET', '/api/activites'); $h = '<h1>' . t('catalog') . '</h1>';
    foreach ($l ?: [] as $a) $h .= act_card($a, 'catalog');
    layout($h . ($l ? '' : '<p class="muted">' . t('none') . '</p>'));
}
function do_inscrire() {
    $id = pid(); [$c, $r] = api('POST', '/api/activites/' . $id . '/inscription');
    if ($c === 402) { [$c2, $r2] = api('POST', '/api/paiements/checkout', ['type' => 'formation', 'id' => $id]); if ($c2 === 200) redirect($r2['url']); flash('err', api_err($c2, $r2)); redirect('/catalogue'); }
    if ($c === 201) flash('ok', tr('enrolled_ok')); else flash('err', api_err($c, $r));
    redirect('/catalogue');
}
function do_desinscrire() { act('DELETE', '/api/activites/' . pid() . '/inscription', null, 'cancelled', '/planning'); }
function page_planning() {
    [, $l] = api('GET', '/api/planning'); $h = '<h1>' . t('planning') . '</h1>';
    foreach ($l ?: [] as $a) $h .= act_card($a, 'planning');
    layout($h . ($l ? '' : '<p class="muted">' . t('none') . '</p>'));
}

// ---------- Projets, score, communauté
function page_projets() {
    global $MAT;
    if (posted()) {
        [$c, $r] = api('POST', '/api/projets', ['titre' => $_POST['titre'] ?? '', 'description' => $_POST['description'] ?? '', 'materiau' => $_POST['materiau'] ?? '']);
        if ($c === 201) redirect('/projet?id=' . (int)$r['id']);
        flash('err', api_err($c, $r)); redirect('/projets');
    }
    [, $l] = api('GET', '/api/projets/mine');
    $rows = [];
    foreach ($l ?: [] as $p) $rows[] = ['<a href="/projet?id=' . (int)$p['id'] . '">' . e($p['titre']) . '</a>', t('mat_' . $p['materiau']), badge($p['statut']), (int)$p['etapes'], (float)$p['dechets_evites_kg'] . ' kg', $p['public'] ? '✔' : ''];
    layout('<h1>' . t('projects') . '</h1><form method="post" class="col card"><h3>' . t('new_project') . '</h3><input name="titre" placeholder="' . t('title') . '" required><textarea name="description" placeholder="' . t('desc') . '"></textarea><select name="materiau">' . opts($MAT, 'bois', 'mat_') . '</select><button>' . t('create') . '</button></form>' . table(['title', 'material', 'status', 'steps', 'waste_avoided', 'shared'], $rows));
}
function page_projet() {
    $id = (int)($_GET['id'] ?? 0); $self = '/projet?id=' . $id;
    [$c, $p] = api('GET', '/api/projets/' . $id);
    if ($c !== 200) error_page(404);
    $mine = !empty($p['mine']);
    $h = '<h1>' . e($p['titre']) . ' ' . badge($p['statut']) . '</h1><p class="muted">' . t('mat_' . $p['materiau']) . ($mine ? '' : ' · ' . e($p['prenom'])) . '</p><div class="card">' . nl2br(e($p['description'])) . '</div>';
    if ($p['statut'] === 'termine') $h .= '<div class="card"><b>' . (float)$p['dechets_evites_kg'] . ' kg</b> ' . t('waste_avoided') . ' · <b>' . (float)$p['ressources_economisees'] . ' kg</b> CO₂e</div>';
    $h .= '<h2>' . t('steps') . '</h2>';
    foreach ($p['etapes_list'] as $i => $s) $h .= '<div class="card"><b>' . ($i + 1) . '. ' . e($s['titre']) . '</b><p>' . nl2br(e($s['contenu'])) . '</p>' . ($mine && $p['statut'] === 'en_cours' ? btnform('/projet/etape/supprimer', ['id' => $id, 'eid' => $s['id']], 'delete', 'red') : '') . '</div>';
    $h .= '<h2>' . t('linked_items') . '</h2>';
    foreach ($p['objets'] as $o) $h .= '<div class="card"><a href="/annonce?id=' . (int)$o['id'] . '">' . e($o['titre']) . '</a> ' . ($mine ? btnform('/projet/objet/retirer', ['id' => $id, 'aid' => $o['id']], 'remove', 'grey') : '') . '</div>';
    if (!$p['objets']) $h .= '<p class="muted">' . t('none') . '</p>';
    if ($mine) {
        $h .= '<h2>' . t('manage') . '</h2>';
        if ($p['statut'] === 'en_cours') {
            $h .= '<form method="post" action="/projet/etape" class="col card">' . hid('id', $id) . '<h3>' . t('add_step') . '</h3><input name="titre" placeholder="' . t('title') . '" required><textarea name="contenu" placeholder="' . t('desc') . '"></textarea><button>' . t('add') . '</button></form>'
                . '<form method="post" action="/projet/objet" class="row card">' . hid('id', $id) . '<input name="annonce_id" type="number" placeholder="' . t('item_id') . '" required><button>' . t('link_item') . '</button></form>'
                . '<form method="post" action="/projet/terminer" class="row card">' . hid('id', $id) . '<input name="kg" type="number" step="0.1" min="0.1" placeholder="' . t('waste_kg') . '" required><button>' . t('finish_project') . '</button></form>';
        }
        $h .= '<form method="post" action="/projet/partager" class="card">' . hid('id', $id) . hid('public', $p['public'] ? '0' : '1') . '<button>' . t($p['public'] ? 'unshare' : 'share') . '</button></form>'
            . btnform('/projet/supprimer', ['id' => $id], 'delete', 'red', 'confirm_delete');
    } elseif (role() === 'admin' && $p['public']) $h .= btnform('/admin/projet/avant', ['id' => $id], $p['mis_en_avant'] ? 'unfeature' : 'feature');
    layout($h);
}
function do_projet_action($a) {
    $id = pid(); $self = '/projet?id=' . $id;
    switch ($a) {
        case 'etape': act('POST', "/api/projets/$id/etapes", ['titre' => $_POST['titre'] ?? '', 'contenu' => $_POST['contenu'] ?? ''], 'saved', $self);
        case 'etape/supprimer': act('DELETE', "/api/projets/$id/etapes/" . (int)$_POST['eid'], null, 'deleted', $self);
        case 'objet': act('POST', "/api/projets/$id/objets", ['annonce_id' => (int)($_POST['annonce_id'] ?? 0)], 'saved', $self);
        case 'objet/retirer': act('DELETE', "/api/projets/$id/objets/" . (int)$_POST['aid'], null, 'saved', $self);
        case 'terminer': act('POST', "/api/projets/$id/terminer", ['kg' => (float)($_POST['kg'] ?? 0)], 'project_done', $self);
        case 'partager': act('POST', "/api/projets/$id/partager", ['public' => ($_POST['public'] ?? '0') === '1'], 'saved', $self);
        case 'supprimer': act('DELETE', "/api/projets/$id", null, 'deleted', '/projets');
    }
}
function page_score() {
    [, $s] = api('GET', '/api/score');
    $rows = []; foreach ($s['par_materiau'] ?? [] as $m) $rows[] = [t('mat_' . $m['materiau']), (int)$m['projets'], round((float)$m['kg'], 1) . ' kg', round((float)$m['co2'], 1) . ' kg'];
    layout('<h1>' . t('score') . '</h1><div class="card center"><div style="font-size:3em;font-weight:700;color:var(--green)">' . (int)($s['score'] ?? 0) . '</div><b>' . t('level_' . ($s['niveau'] ?? 'debutant')) . '</b><p class="muted">' . t('score_help') . '</p></div><div class="grid"><div class="card stat"><b>' . round((float)($s['kg'] ?? 0), 1) . ' kg</b>' . t('waste_avoided') . '</div><div class="card stat"><b>' . round((float)($s['co2'] ?? 0), 1) . ' kg</b>CO₂e</div></div><h2>' . t('by_material') . '</h2>' . table(['material', 'projects', 'waste_avoided', 'CO₂e'], $rows));
}
function page_communaute() {
    [, $l] = api('GET', '/api/communaute'); $h = '<h1>' . t('community') . '</h1>';
    foreach ($l ?: [] as $p) $h .= '<div class="card">' . ($p['mis_en_avant'] ? '<span class="badge b-valide">★ ' . t('featured') . '</span> ' : '') . '<h3><a href="/projet?id=' . (int)$p['id'] . '">' . e($p['titre']) . '</a></h3><small>' . t('mat_' . $p['materiau']) . ' · ' . e($p['prenom']) . ' · ' . badge($p['statut']) . '</small><p>' . e(mb_strimwidth((string)$p['description'], 0, 160, '…')) . '</p></div>';
    layout($h . ($l ? '' : '<p class="muted">' . t('none') . '</p>'));
}

// ---------- Contrats (professionnel)
function page_contrats() {
    if (posted()) act('POST', '/api/contrats', ['type' => $_POST['type'] ?? '', 'titre' => $_POST['titre'] ?? '', 'mensuel' => (float)($_POST['mensuel'] ?? 0), 'mois' => (int)($_POST['mois'] ?? 0)], 'contract_requested', '/contrats');
    [, $l] = api('GET', '/api/contrats'); $rows = [];
    foreach ($l ?: [] as $c) $rows[] = [t('ct_' . $c['type']), e($c['titre']), e($c['debut']) . ' → ' . e($c['fin']), money($c['montant']), badge($c['statut']), $c['paye'] ? badge('paye') : ($c['statut'] === 'actif' ? btnform('/contrat/payer', ['id' => $c['id']], 'pay') : '')];
    layout('<h1>' . t('contracts') . '</h1><form method="post" class="col card"><h3>' . t('request_contract') . '</h3><select name="type">' . opts(['publicite', 'partenariat'], 'publicite', 'ct_') . '</select><input name="titre" placeholder="' . t('title') . '" required><input name="mensuel" type="number" min="100" max="500" step="10" value="150" required><small>' . t('monthly_help') . '</small><input name="mois" type="number" min="1" max="24" value="3" required><button>' . t('request') . '</button></form>' . table(['type', 'title', 'period', 'amount', 'status', 'actions'], $rows));
}
function do_contrat_payer() {
    [$c, $r] = api('POST', '/api/paiements/checkout', ['type' => 'contrat', 'id' => pid()]);
    if ($c === 200) redirect($r['url']);
    flash('err', api_err($c, $r)); redirect('/contrats');
}

// ---------- Conseils, news, forum
function page_contenus($type) {
    [, $l] = api('GET', '/api/contenus?type=' . $type); $h = '<h1>' . t($type === 'conseil' ? 'tips' : 'news') . '</h1>';
    foreach ($l ?: [] as $c) $h .= '<div class="card"><h3>' . e($c['titre']) . '</h3><small>' . dt($c['created']) . ' · ' . e($c['auteur']) . '</small><p>' . nl2br(e($c['corps'])) . '</p></div>';
    layout($h . ($l ? '' : '<p class="muted">' . t('none') . '</p>'));
}
function page_forum() {
    if (posted()) { [$c, $r] = api('POST', '/api/forum', ['titre' => $_POST['titre'] ?? '', 'message' => $_POST['message'] ?? '']); if ($c === 201) redirect('/forum/sujet?id=' . (int)$r['id']); flash('err', api_err($c, $r)); redirect('/forum'); }
    [, $l] = api('GET', '/api/forum'); $rows = [];
    foreach ($l ?: [] as $s) $rows[] = ['<a href="/forum/sujet?id=' . (int)$s['id'] . '">' . e($s['titre']) . '</a>' . ($s['cache'] ? ' ' . badge('refuse') : ''), e($s['auteur']), (int)$s['messages'], dt($s['created'])];
    layout('<h1>' . t('forum') . '</h1><form method="post" class="col card"><h3>' . t('new_topic') . '</h3><input name="titre" placeholder="' . t('title') . '" required><textarea name="message" placeholder="' . t('message') . '" required></textarea><button>' . t('post_btn') . '</button></form>' . table(['topic', 'author', 'messages', 'date'], $rows));
}
function page_forum_sujet() {
    $id = (int)($_GET['id'] ?? 0); [$c, $s] = api('GET', '/api/forum/' . $id);
    if ($c !== 200) error_page(404);
    $staff = in_array(role(), ['salarie', 'admin']);
    $h = '<h1>' . e($s['titre']) . '</h1>' . ($staff ? btnform('/forum/cacher', ['id' => $id], $s['cache'] ? 'unhide_topic' : 'hide_topic', 'grey') : '');
    foreach ($s['messages'] as $m) {
        $h .= '<div class="card"><b>' . e($m['auteur']) . '</b> <small>' . t('role_' . $m['role']) . ' · ' . dt($m['created']) . '</small>';
        $h .= $m['modere'] ? '<p class="muted"><i>' . t('moderated') . '</i>' . ($staff ? ' — ' . nl2br(e($m['contenu'])) : '') . '</p>' : '<p>' . nl2br(e($m['contenu'])) . '</p>';
        if ($staff) $h .= btnform('/forum/masquer', ['mid' => $m['id'], 'id' => $id], $m['modere'] ? 'restore' : 'hide', 'grey');
        $h .= '</div>';
    }
    layout($h . '<form method="post" action="/forum/repondre" class="col card">' . hid('id', $id) . '<textarea name="contenu" placeholder="' . t('message') . '" required></textarea><button>' . t('reply') . '</button></form>');
}
function do_forum($a) {
    $id = pid();
    if ($a === 'repondre') act('POST', "/api/forum/$id/messages", ['contenu' => $_POST['contenu'] ?? ''], 'saved', "/forum/sujet?id=$id");
    if ($a === 'masquer') act('POST', '/api/forum/messages/' . (int)$_POST['mid'] . '/masquer', null, 'saved', "/forum/sujet?id=$id");
    if ($a === 'cacher') act('POST', "/api/forum/$id/cacher", null, 'saved', "/forum/sujet?id=$id");
}

// ---------- Espace salarié
function act_form($a = []) {
    $v = fn($k) => e($a[$k] ?? '');
    return '<form method="post" action="/salarie/activites" class="col card">' . (isset($a['id']) ? hid('id', $a['id']) : '') . '<h3>' . t(isset($a['id']) ? 'edit' : 'new_activity') . '</h3><select name="type">' . opts(['formation', 'atelier', 'evenement', 'service'], $a['type'] ?? 'atelier', '*') . '</select>'
        . '<input name="titre" placeholder="' . t('title') . '" value="' . $v('titre') . '" required><textarea name="description" placeholder="' . t('desc') . '">' . $v('description') . '</textarea>'
        . '<input name="debut" type="datetime-local" value="' . e(isset($a['debut']) ? str_replace(' ', 'T', substr($a['debut'], 0, 16)) : '') . '" required><input name="lieu" placeholder="' . t('location') . '" value="' . $v('lieu') . '">'
        . '<input name="prix" type="number" step="0.01" min="0" value="' . e($a['prix'] ?? 0) . '" placeholder="' . t('price') . '"><input name="places" type="number" min="1" value="' . e($a['places'] ?? 10) . '" placeholder="' . t('places') . '"><button>' . t('submit') . '</button></form>';
}
function act_payload() { return ['type' => $_POST['type'] ?? '', 'titre' => $_POST['titre'] ?? '', 'description' => $_POST['description'] ?? '', 'debut' => str_replace('T', ' ', $_POST['debut'] ?? '') . ':00', 'lieu' => $_POST['lieu'] ?? '', 'prix' => (float)($_POST['prix'] ?? 0), 'places' => (int)($_POST['places'] ?? 0)]; }
function page_sal_activites() {
    if (posted()) {
        if (isset($_POST['id'])) act('PUT', '/api/salarie/activites/' . pid(), act_payload(), 'activity_sent', '/salarie/activites');
        act('POST', '/api/activites', act_payload(), 'activity_sent', '/salarie/activites');
    }
    [, $l] = api('GET', '/api/salarie/activites'); $rows = [];
    foreach ($l ?: [] as $a) $rows[] = [e($a['titre']), t($a['type']), dt($a['debut']), (int)$a['inscrits'] . '/' . (int)$a['places'], badge($a['statut']),
        '<a href="/salarie/activite?id=' . (int)$a['id'] . '">' . t('edit') . '</a> · <a href="/salarie/inscrits?id=' . (int)$a['id'] . '">' . t('enrolled_list') . '</a> ' . btnform('/salarie/activite/supprimer', ['id' => $a['id']], 'delete', 'red', 'confirm_delete')];
    layout('<h1>' . t('my_activities') . '</h1>' . act_form() . table(['title', 'type', 'date', 'places', 'status', 'actions'], $rows));
}
function page_sal_activite() {
    [, $l] = api('GET', '/api/salarie/activites'); $a = null;
    foreach ($l ?: [] as $x) if ((int)$x['id'] === (int)($_GET['id'] ?? 0)) $a = $x;
    if (!$a) error_page(404);
    layout('<p class="muted">' . t('edit_revalidate') . '</p>' . act_form($a));
}
function page_sal_inscrits() {
    [, $l] = api('GET', '/api/salarie/activites/' . (int)($_GET['id'] ?? 0) . '/inscrits'); $rows = [];
    foreach ($l ?: [] as $u) $rows[] = [e(trim($u['prenom'] . ' ' . $u['nom'])), e($u['email']), dt($u['created'])];
    layout(page('enrolled_list', table(['name', 'email', 'date'], $rows)) . '<p><a href="/salarie/activites">← ' . t('my_activities') . '</a></p>');
}
function page_sal_contenus() {
    if (posted()) {
        if (isset($_POST['id']) && isset($_POST['edit'])) act('PUT', '/api/contenus/' . pid(), ['titre' => $_POST['titre'] ?? '', 'corps' => $_POST['corps'] ?? ''], 'saved', '/salarie/contenus');
        act('POST', '/api/contenus', ['type' => $_POST['type'] ?? '', 'titre' => $_POST['titre'] ?? '', 'corps' => $_POST['corps'] ?? ''], 'published', '/salarie/contenus');
    }
    $h = '<h1>' . t('manage_content') . '</h1><form method="post" class="col card"><select name="type"><option value="conseil">' . t('tips') . '</option><option value="news">' . t('news') . '</option></select><input name="titre" placeholder="' . t('title') . '" required><textarea name="corps" placeholder="' . t('content') . '" required></textarea><button>' . t('publish') . '</button></form>';
    foreach (['conseil' => 'tips', 'news' => 'news'] as $ty => $lab) {
        [, $l] = api('GET', '/api/contenus?type=' . $ty); $h .= '<h2>' . t($lab) . '</h2>';
        foreach ($l ?: [] as $c) {
            $h .= '<div class="card"><h3>' . e($c['titre']) . '</h3><small>' . dt($c['created']) . ' · ' . e($c['auteur']) . '</small><p>' . nl2br(e($c['corps'])) . '</p>';
            if ((int)$c['auteur_id'] === (int)($_SESSION['uid'] ?? 0) || role() === 'admin')
                $h .= '<details><summary>' . t('edit') . '</summary><form method="post" class="col">' . hid('id', $c['id']) . hid('edit', 1) . '<input name="titre" value="' . e($c['titre']) . '" required><textarea name="corps" required>' . e($c['corps']) . '</textarea><button>' . t('save') . '</button></form></details> ' . btnform('/salarie/contenu/supprimer', ['id' => $c['id']], 'delete', 'red', 'confirm_delete');
            $h .= '</div>';
        }
    }
    layout($h);
}
