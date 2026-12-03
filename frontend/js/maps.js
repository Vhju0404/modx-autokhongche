(function () {
  'use strict';

  var KC = (window.KC = window.KC || {});

  var NRO_MAP_NAMES = [
    'Làng Aru', 'Đồi hoa cúc', 'Thung lũng tre', 'Rừng nấm', 'Rừng xương',
    'Đảo Kamê', 'Đông Karin', 'Làng Mori', 'Đồi nấm tím', 'Thị trấn Moori',
    'Thung lũng Namếc', 'Thung lũng Maima', 'Vực maima', 'Đảo Guru', 'Làng Kakarot',
    'Đồi hoang', 'Làng Plant', 'Rừng nguyên sinh', 'Rừng thông Xayda', 'Thành phố Vegeta',
    'Vách núi đen', 'Nhà Gôhan', 'Nhà Moori', 'Nhà Broly', 'Trạm tàu vũ trụ (TĐ)',
    'Trạm tàu vũ trụ (NM)', 'Trạm tàu vũ trụ (XD)', 'Rừng Bamboo', 'Rừng dương xỉ', 'Nam Kamê',
    'Đảo Bulông', 'Núi hoa vàng', 'Núi hoa tím', 'Nam Guru', 'Đông Nam Guru',
    'Rừng cọ', 'Rừng đá', 'Thung lũng đen', 'Bờ vực đen', 'Vách núi Aru',
    'Vách núi Moori', 'Vực Plant', 'Vách núi Aru (Đ)', 'Vách núi Moori (Đ)', 'Vách núi Kakarot',
    'Thần điện', 'Tháp Karin', 'Rừng Karin', 'Hành tinh Kaio', 'Phòng tập thời gian',
    'Thánh địa Kaio', 'Đấu trường', 'Đại hội võ thuật', 'Tường thành 1', 'Tầng 3',
    'Tầng 1', 'Tầng 2', 'Tầng 4', 'Tường thành 2', 'Tường thành 3',
    'Trại độc nhãn 1', 'Trại độc nhãn 2', 'Trại độc nhãn 3', 'Trại lính Fide', 'Núi dây leo',
    'Núi cây quỷ', 'Trại quỷ già', 'Vực chết', 'Thung lũng Nappa', 'Vực cấm',
    'Núi Appule', 'Căn cứ Raspberry', 'Thung lũng Raspberry', 'Thung lũng chết', 'Đồi cây Fide',
    'Khe núi tử thần', 'Núi đá', 'Rừng đá (Fide)', 'Lãnh địa Fize', 'Núi khỉ đỏ',
    'Núi khỉ vàng', 'Hang quỷ chim', 'Núi khỉ đen', 'Hang khỉ đen', 'Siêu Thị',
    'Hành tinh M-2 (NRD 1★)', 'Hành tinh Polaris (NRD 2★)', 'Hành tinh Cretaceous (NRD 3★)',
    'Hành tinh Monmaasu (NRD 4★)', 'Hành tinh Rudeeze (NRD 5★)', 'Hành tinh Gelbo (NRD 6★)',
    'Hành tinh Tigere (NRD 7★)', 'Thành phố phía đông', 'Thành phố phía nam', 'Đảo Balê',
    'Map 95', 'Cao nguyên', 'Thành phố phía bắc', 'Ngọn núi phía bắc', 'Thung lũng phía bắc',
    'Thị trấn Ginder', 'Map 101', 'Nhà Bunma', 'Võ đài Xên bọ hung', 'Sân sau siêu thị',
    'Cánh đồng tuyết', 'Rừng tuyết', 'Núi tuyết', 'Dòng sông băng', 'Rừng băng',
    'Hang băng', 'Đông Nam Karin', 'Võ đài Hạt Mít', 'Đại hội võ thuật', 'Cổng phi thuyền',
    'Phòng chờ', 'Thánh địa Kaio', 'Cửa Ải 1', 'Cửa Ải 2', 'Cửa Ải 3',
    'Phòng chỉ huy', 'Đấu trường', 'Ngũ Hành Sơn 1', 'Ngũ Hành Sơn 2', 'Ngũ Hành Sơn 3',
    'Võ đài Bang', 'Thành phố Santa', 'Cổng phi thuyền', 'Bụng Mabư', 'Đại hội võ thuật',
    'Đại hội võ thuật Vũ Trụ', 'Hành Tinh Yardart', 'Hành Tinh Yardart 2', 'Hành Tinh Yardart 3', 'ĐHVT Vũ Trụ 6-7',
    'Động hải tặc', 'Hang Bạch Tuộc', 'Động kho báu', 'Cảng hải tặc', 'Hành tinh Potaufeu',
    'Hang động Potaufeu', 'Con đường rắn độc 1', 'Con đường rắn độc 2', 'Con đường rắn độc 3', 'Hoang mạc',
    'Võ Đài Siêu Cấp', 'Tây Karin', 'Sa mạc', 'Lâu đài Lychee', 'Thành phố Santa (2)',
    'Lôi Đài', 'Hành tinh bóng tối', 'Vùng đất băng giá', 'Lãnh địa bang hội', 'Hành tinh Bill',
    'Hành tinh ngục tù', 'Tây thánh địa', 'Đông thánh địa', 'Bắc thánh địa', 'Nam thánh địa',
    'Khu hang động', 'Bìa rừng nguyên thủy', 'Rừng nguyên thủy', 'Làng Plant nguyên thủy', 'Tranh ngọc Namếc'
  ];

  var HOT_COMBAT_MAPS = [85, 86, 87, 88, 89, 90, 91, 5, 13, 20, 42, 43, 44, 68, 79, 80, 82, 83, 92, 93, 96, 97, 103, 105, 106, 107, 108, 109, 110, 113, 155];

  function mapName(id) {
    var n = parseInt(id, 10);
    if (isNaN(n) || n < 0) return 'Tự do';
    if (n >= 0 && n < NRO_MAP_NAMES.length) return NRO_MAP_NAMES[n];
    return 'Map ' + n;
  }

  function mapShort(id) {
    var n = parseInt(id, 10);
    if (isNaN(n) || n < 0) return 'Tự do';
    return n + ' · ' + mapName(n);
  }

  function buildMapOptions(selectedId) {
    var sel = parseInt(selectedId, 10);
    if (isNaN(sel)) sel = -1;
    var html = '<option value="-1"' + (sel === -1 ? ' selected' : '') + '>-1 · Tự do (không ép map)</option>';
    html += '<optgroup label="★ Map NRD · Boss · Hay Combat">';
    for (var i = 0; i < HOT_COMBAT_MAPS.length; i++) {
      var id = HOT_COMBAT_MAPS[i];
      html += '<option value="' + id + '"' + (sel === id ? ' selected' : '') + '>' + KC.esc(id + '. ' + mapName(id)) + '</option>';
    }
    html += '</optgroup>';
    html += '<optgroup label="Tất cả 165 Map NRO (0..164)">';
    for (var m = 0; m < NRO_MAP_NAMES.length; m++) {
      var inHot = HOT_COMBAT_MAPS.indexOf(m) !== -1;
      html += '<option value="' + m + '"' + (sel === m && !inHot ? ' selected' : '') + '>' + KC.esc(m + '. ' + NRO_MAP_NAMES[m]) + '</option>';
    }
    html += '</optgroup>';
    return html;
  }

  KC.NRO_MAP_NAMES = NRO_MAP_NAMES;
  KC.mapName = mapName;
  KC.mapShort = mapShort;
  KC.buildMapOptions = buildMapOptions;
})();
