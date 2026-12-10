-- ----------------------------
-- Table structure for mac_actor
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}actor`;
CREATE TABLE `{prefix}actor` (
  `actor_id` int(10) unsigned NOT NULL AUTO_INCREMENT,
  `type_id` smallint(6) unsigned NOT NULL DEFAULT '0' ,
  `type_id_1` smallint(6) unsigned NOT NULL DEFAULT '0' ,
  `actor_name` varchar(255) NOT NULL DEFAULT '',
  `actor_en` varchar(255) NOT NULL DEFAULT '',
  `actor_alias` varchar(255) NOT NULL DEFAULT '' ,
  `actor_status` tinyint(1) unsigned NOT NULL DEFAULT '0' ,
  `actor_lock` tinyint(1) unsigned NOT NULL DEFAULT '0' ,
  `actor_letter` char(1) NOT NULL DEFAULT '' ,
  `actor_sex` char(1) NOT NULL DEFAULT '',
  `actor_color` varchar(6) NOT NULL DEFAULT '' ,
  `actor_pic` varchar(1024) NOT NULL DEFAULT '' ,
  `actor_blurb` varchar(255) NOT NULL DEFAULT '',
  `actor_remarks` varchar(100) NOT NULL DEFAULT '' ,
  `actor_area` varchar(20) NOT NULL DEFAULT '',
  `actor_height` varchar(10) NOT NULL DEFAULT '' ,
  `actor_weight` varchar(10) NOT NULL DEFAULT '' ,
  `actor_birthday` varchar(10) NOT NULL DEFAULT '' ,
  `actor_birtharea` varchar(20) NOT NULL DEFAULT '',
  `actor_blood` varchar(10) NOT NULL DEFAULT '' ,
  `actor_starsign` varchar(10) NOT NULL DEFAULT '',
  `actor_school` varchar(20) NOT NULL DEFAULT '',
  `actor_works` varchar(255) NOT NULL DEFAULT '',
  `actor_tag` varchar(255) NOT NULL DEFAULT '',
  `actor_class` varchar(255) NOT NULL DEFAULT '',
  `actor_level` tinyint(1) unsigned NOT NULL DEFAULT '0' ,
  `actor_time` int(10) unsigned NOT NULL DEFAULT '0',
  `actor_time_add` int(10) unsigned NOT NULL DEFAULT '0',
  `actor_time_hits` int(10) unsigned NOT NULL DEFAULT '0',
  `actor_time_make` int(10) unsigned NOT NULL DEFAULT '0',
  `actor_hits` mediumint(8) unsigned NOT NULL DEFAULT '0',
  `actor_hits_day` mediumint(8) unsigned NOT NULL DEFAULT '0',
  `actor_hits_week` mediumint(8) unsigned NOT NULL DEFAULT '0',
  `actor_hits_month` mediumint(8) unsigned NOT NULL DEFAULT '0',
  `actor_score` decimal(3,1) unsigned NOT NULL DEFAULT '0.0',
  `actor_score_all` mediumint(8) unsigned NOT NULL DEFAULT '0',
  `actor_score_num` mediumint(8) unsigned NOT NULL DEFAULT '0',
  `actor_up` mediumint(8) unsigned NOT NULL DEFAULT '0',
  `actor_down` mediumint(8) unsigned NOT NULL DEFAULT '0',
  `actor_tpl` varchar(30) NOT NULL DEFAULT '',
  `actor_jumpurl` varchar(150) NOT NULL DEFAULT '',
  `actor_content` text NOT NULL ,
  PRIMARY KEY (`actor_id`),
  KEY `type_id` (`type_id`) USING BTREE,
  KEY `type_id_1` (`type_id_1`) USING BTREE,
  KEY `actor_name` (`actor_name`) USING BTREE,
  KEY `actor_en` (`actor_en`) USING BTREE,
  KEY `actor_letter` (`actor_letter`) USING BTREE,
  KEY `actor_level` (`actor_level`) USING BTREE,
  KEY `actor_time` (`actor_time`) USING BTREE,
  KEY `actor_time_add` (`actor_time_add`) USING BTREE,
  KEY `actor_sex` (`actor_sex`),
  KEY `actor_area` (`actor_area`),
  KEY `actor_up` (`actor_up`),
  KEY `actor_down` (`actor_down`),
  KEY `actor_tag` (`actor_tag`),
  KEY `actor_class` (`actor_class`),
  KEY `actor_score` (`actor_score`),
  KEY `actor_score_all` (`actor_score_all`),
  KEY `actor_score_num` (`actor_score_num`)
) ENGINE=MyISAM AUTO_INCREMENT=1 DEFAULT CHARSET=utf8;

-- ----------------------------
-- Table structure for mac_admin
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}admin`;
CREATE TABLE `{prefix}admin` (
  `admin_id` smallint(6) unsigned NOT NULL AUTO_INCREMENT,
  `admin_name` varchar(30) NOT NULL DEFAULT '',
  `admin_pwd` varchar(255) NOT NULL DEFAULT '',
  `admin_random` char(32) NOT NULL DEFAULT '',
  `admin_status` tinyint(1) unsigned NOT NULL DEFAULT '1',
  `admin_auth` text NOT NULL,
  `admin_login_time` int(10) unsigned NOT NULL DEFAULT '0',
  `admin_login_ip` int(10) unsigned NOT NULL DEFAULT '0',
  `admin_login_num` int(10) unsigned NOT NULL DEFAULT '0',
  `admin_last_login_time` int(10) unsigned NOT NULL DEFAULT '0',
  `admin_last_login_ip` int(10) unsigned NOT NULL DEFAULT '0',
  PRIMARY KEY (`admin_id`),
  KEY `admin_name` (`admin_name`)
) ENGINE=MyISAM AUTO_INCREMENT=1 DEFAULT CHARSET=utf8 ;

-- ----------------------------
-- Table structure for mac_annex
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}annex`;
CREATE TABLE `{prefix}annex` (
  `annex_id` int(10) unsigned NOT NULL AUTO_INCREMENT,
  `annex_time` int(10) unsigned NOT NULL DEFAULT '0',
  `annex_file` varchar(255) NOT NULL DEFAULT '',
  `annex_size` int(10) unsigned NOT NULL DEFAULT '0',
  `annex_type` varchar(8) NOT NULL DEFAULT '',
  PRIMARY KEY (`annex_id`),
  KEY `annex_time` (`annex_time`),
  KEY `annex_file` (`annex_file`),
  KEY `annex_type` (`annex_type`)
) ENGINE=MyISAM AUTO_INCREMENT=1 DEFAULT CHARSET=utf8;

-- ----------------------------
-- Table structure for mac_art
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}art`;
CREATE TABLE `{prefix}art` (
  `art_id` int(10) unsigned NOT NULL AUTO_INCREMENT,
  `type_id` smallint(6) unsigned NOT NULL DEFAULT '0' ,
  `type_id_1` smallint(6) unsigned NOT NULL DEFAULT '0' ,
  `group_id` smallint(6) unsigned NOT NULL DEFAULT '0' ,
  `art_name` varchar(255) NOT NULL DEFAULT '' ,
  `art_sub` varchar(255) NOT NULL DEFAULT '' ,
  `art_en` varchar(255) NOT NULL DEFAULT '' ,
  `art_status` tinyint(1) unsigned NOT NULL DEFAULT '0' ,
  `art_letter` char(1) NOT NULL DEFAULT '' ,
  `art_color` varchar(6) NOT NULL DEFAULT '' ,
  `art_from` varchar(30) NOT NULL DEFAULT '' ,
  `art_author` varchar(30) NOT NULL DEFAULT '' ,
  `art_tag` varchar(100) NOT NULL DEFAULT '' ,
  `art_class` varchar(255) NOT NULL DEFAULT '' ,
  `art_pic` varchar(1024) NOT NULL DEFAULT '' ,
  `art_pic_thumb` varchar(1024) NOT NULL DEFAULT '' ,
  `art_pic_slide` varchar(1024) NOT NULL DEFAULT '' ,
  `art_pic_screenshot` text,
  `art_blurb` varchar(255) NOT NULL DEFAULT '' ,
  `art_remarks` varchar(100) NOT NULL DEFAULT '' ,
  `art_jumpurl` varchar(150) NOT NULL DEFAULT '' ,
  `art_tpl` varchar(30) NOT NULL DEFAULT '' ,
  `art_level` tinyint(1) unsigned NOT NULL DEFAULT '0' ,
  `art_lock` tinyint(1) unsigned NOT NULL DEFAULT '0' ,
  `art_points` smallint(6) unsigned NOT NULL DEFAULT '0' ,
  `art_points_detail` smallint(6) unsigned NOT NULL DEFAULT '0' ,
  `art_up` mediumint(8) unsigned NOT NULL DEFAULT '0' ,
  `art_down` mediumint(8) unsigned NOT NULL DEFAULT '0' ,
  `art_hits` mediumint(8) unsigned NOT NULL DEFAULT '0' ,
  `art_hits_day` mediumint(8) unsigned NOT NULL DEFAULT '0' ,
  `art_hits_week` mediumint(8) unsigned NOT NULL DEFAULT '0' ,
  `art_hits_month` mediumint(8) unsigned NOT NULL DEFAULT '0' ,
  `art_time` int(10) unsigned NOT NULL DEFAULT '0' ,
  `art_time_add` int(10) unsigned NOT NULL DEFAULT '0' ,
  `art_time_update` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '采集更新时间',
  `art_time_hits` int(10) unsigned NOT NULL DEFAULT '0' ,
  `art_time_make` int(10) unsigned NOT NULL DEFAULT '0' ,
  `art_recycle_time` int(10) unsigned NOT NULL DEFAULT '0' ,
  `art_score` decimal(3,1) unsigned NOT NULL DEFAULT '0.0' ,
  `art_score_all` mediumint(8) unsigned NOT NULL DEFAULT '0' ,
  `art_score_num` mediumint(8) unsigned NOT NULL DEFAULT '0' ,
  `art_rel_art` varchar(255) NOT NULL DEFAULT '' ,
  `art_rel_vod` varchar(255) NOT NULL DEFAULT '' ,
  `art_pwd` varchar(10) NOT NULL DEFAULT '' ,
  `art_pwd_url` varchar(255) NOT NULL DEFAULT '' ,
  `art_title` mediumtext NOT NULL ,
  `art_note` mediumtext NOT NULL ,
  `art_content` mediumtext NOT NULL ,
  `art_play_from` longtext COMMENT '小说播放源(JSON格式)',
  `art_play_url` longtext COMMENT '小说章节地址(兼容字段)',
  `art_play_server` longtext COMMENT '小说播放源服务器(兼容字段)',
  `art_play_note` longtext COMMENT '小说播放源备注(兼容字段)',
  `art_chapter_from` longtext COMMENT '小说源(JSON格式)',
  `art_chapter_url` longtext COMMENT '小说章节地址(兼容字段)',
  `art_chapter_note` longtext COMMENT '小说源备注(兼容字段)',
  PRIMARY KEY (`art_id`),
  KEY `type_id` (`type_id`) USING BTREE,
  KEY `type_id_1` (`type_id_1`) USING BTREE,
  KEY `art_level` (`art_level`) USING BTREE,
  KEY `art_hits` (`art_hits`) USING BTREE,
  KEY `art_time` (`art_time`) USING BTREE,
  KEY `art_letter` (`art_letter`) USING BTREE,
  KEY `art_down` (`art_down`) USING BTREE,
  KEY `art_up` (`art_up`) USING BTREE,
  KEY `art_tag` (`art_tag`) USING BTREE,
  KEY `art_name` (`art_name`) USING BTREE,
  KEY `art_enn` (`art_en`) USING BTREE,
  KEY `art_hits_day` (`art_hits_day`) USING BTREE,
  KEY `art_hits_week` (`art_hits_week`) USING BTREE,
  KEY `art_hits_month` (`art_hits_month`) USING BTREE,
  KEY `art_time_add` (`art_time_add`) USING BTREE,
  KEY `art_time_make` (`art_time_make`) USING BTREE,
  KEY `art_lock` (`art_lock`),
  KEY `art_score` (`art_score`),
  KEY `art_score_all` (`art_score_all`),
  KEY `art_score_num` (`art_score_num`)
) ENGINE=MyISAM AUTO_INCREMENT=1 DEFAULT CHARSET=utf8 ;

-- ----------------------------
-- Table structure for mac_manga
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}manga`;
CREATE TABLE `{prefix}manga` (
  `manga_id` int(10) unsigned NOT NULL AUTO_INCREMENT COMMENT '漫画ID',
  `type_id` smallint(6) unsigned NOT NULL DEFAULT '0' COMMENT '主分类ID',
  `type_id_1` smallint(6) unsigned NOT NULL DEFAULT '0' COMMENT '副分类ID',
  `group_id` smallint(6) unsigned NOT NULL DEFAULT '0' COMMENT '会员组ID',
  `manga_name` varchar(255) NOT NULL DEFAULT '' COMMENT '漫画名称',
  `manga_sub` varchar(255) NOT NULL DEFAULT '' COMMENT '副标题',
  `manga_en` varchar(255) NOT NULL DEFAULT '' COMMENT '英文名',
  `manga_status` tinyint(1) unsigned NOT NULL DEFAULT '0' COMMENT '状态(0=锁定,1=正常)',
  `manga_letter` char(1) NOT NULL DEFAULT '' COMMENT '首字母',
  `manga_color` varchar(6) NOT NULL DEFAULT '' COMMENT '标题颜色',
  `manga_from` varchar(30) NOT NULL DEFAULT '' COMMENT '来源',
  `manga_author` varchar(255) NOT NULL DEFAULT '' COMMENT '作者',
  `manga_actor` varchar(255) NOT NULL DEFAULT '' COMMENT '主演',
  `manga_director` varchar(255) NOT NULL DEFAULT '' COMMENT '导演',
  `manga_year` varchar(10) NOT NULL DEFAULT '' COMMENT '年份',
  `manga_area` varchar(20) NOT NULL DEFAULT '' COMMENT '地区',
  `manga_lang` varchar(10) NOT NULL DEFAULT '' COMMENT '语言',
  `manga_tag` varchar(100) NOT NULL DEFAULT '' COMMENT '标签',
  `manga_class` varchar(255) NOT NULL DEFAULT '' COMMENT '扩展分类',
  `manga_pic` varchar(1024) NOT NULL DEFAULT '' COMMENT '封面图',
  `manga_pic_thumb` varchar(1024) NOT NULL DEFAULT '' COMMENT '封面缩略图',
  `manga_pic_slide` varchar(1024) NOT NULL DEFAULT '' COMMENT '封面幻灯图',
  `manga_pic_screenshot` text DEFAULT NULL COMMENT '内容截图',
  `manga_blurb` varchar(255) NOT NULL DEFAULT '' COMMENT '简介',
  `manga_remarks` varchar(100) NOT NULL DEFAULT '' COMMENT '备注(例如：更新至xx话)',
  `manga_jumpurl` varchar(150) NOT NULL DEFAULT '' COMMENT '跳转URL',
  `manga_tpl` varchar(30) NOT NULL DEFAULT '' COMMENT '独立模板',
  `manga_level` tinyint(1) unsigned NOT NULL DEFAULT '0' COMMENT '推荐级别',
  `manga_lock` tinyint(1) unsigned NOT NULL DEFAULT '0' COMMENT '锁定状态(0=未锁,1=已锁)',
  `manga_points` smallint(6) unsigned NOT NULL DEFAULT '0' COMMENT '点播所需积分',
  `manga_points_detail` smallint(6) unsigned NOT NULL DEFAULT '0' COMMENT '每章所需积分',
  `manga_up` mediumint(8) unsigned NOT NULL DEFAULT '0' COMMENT '顶数',
  `manga_down` mediumint(8) unsigned NOT NULL DEFAULT '0' COMMENT '踩数',
  `manga_hits` mediumint(8) unsigned NOT NULL DEFAULT '0' COMMENT '总点击数',
  `manga_hits_day` mediumint(8) unsigned NOT NULL DEFAULT '0' COMMENT '日点击数',
  `manga_hits_week` mediumint(8) unsigned NOT NULL DEFAULT '0' COMMENT '周点击数',
  `manga_hits_month` mediumint(8) unsigned NOT NULL DEFAULT '0' COMMENT '月点击数',
  `manga_time` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '更新时间',
  `manga_time_add` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '添加时间',
  `manga_time_hits` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '点击时间',
  `manga_time_make` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '生成时间',
  `manga_score` decimal(3,1) unsigned NOT NULL DEFAULT '0.0' COMMENT '平均评分',
  `manga_score_all` mediumint(8) unsigned NOT NULL DEFAULT '0' COMMENT '总评分',
  `manga_score_num` mediumint(8) unsigned NOT NULL DEFAULT '0' COMMENT '评分次数',
  `manga_rel_manga` varchar(255) NOT NULL DEFAULT '' COMMENT '关联漫画',
  `manga_rel_vod` varchar(255) NOT NULL DEFAULT '' COMMENT '关联视频',
  `manga_pwd` varchar(10) NOT NULL DEFAULT '' COMMENT '访问密码',
  `manga_pwd_url` varchar(255) NOT NULL DEFAULT '' COMMENT '密码跳转URL',
  `manga_content` mediumtext DEFAULT NULL COMMENT '详细介绍',
  `manga_serial` varchar(20) NOT NULL DEFAULT '0' COMMENT '连载状态(文字)',
  `manga_total` mediumint(8) unsigned NOT NULL DEFAULT '0' COMMENT '总章节数',
  `manga_chapter_from` longtext COMMENT '章节来源',
  `manga_chapter_url` longtext COMMENT '章节URL列表',
  `manga_chapter_note` longtext COMMENT '章节备注(采集)',
  `manga_last_update_time` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '最后更新时间戳',
  `manga_time_update` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '采集更新时间',
  `manga_age_rating` tinyint(1) unsigned NOT NULL DEFAULT '0' COMMENT '年龄分级(0=全年龄,1=12+,2=18+)',
  `manga_orientation` tinyint(1) unsigned NOT NULL DEFAULT '0' COMMENT '阅读方向(1=左到右,2=右到左,3=垂直)',
  `manga_is_vip` tinyint(1) unsigned NOT NULL DEFAULT '0' COMMENT '是否VIP(0=否,1=是)',
  `manga_copyright_info` varchar(255) NOT NULL DEFAULT '' COMMENT '版权信息',
  `manga_recycle_time` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '回收站时间戳，0=正常',
  PRIMARY KEY (`manga_id`),
  KEY `type_id` (`type_id`) USING BTREE,
  KEY `type_id_1` (`type_id_1`) USING BTREE,
  KEY `manga_level` (`manga_level`) USING BTREE,
  KEY `manga_hits` (`manga_hits`) USING BTREE,
  KEY `manga_time` (`manga_time`) USING BTREE,
  KEY `manga_letter` (`manga_letter`) USING BTREE,
  KEY `manga_down` (`manga_down`) USING BTREE,
  KEY `manga_up` (`manga_up`) USING BTREE,
  KEY `manga_tag` (`manga_tag`) USING BTREE,
  KEY `manga_name` (`manga_name`) USING BTREE,
  KEY `manga_en` (`manga_en`) USING BTREE,
  KEY `manga_hits_day` (`manga_hits_day`) USING BTREE,
  KEY `manga_hits_week` (`manga_hits_week`) USING BTREE,
  KEY `manga_hits_month` (`manga_hits_month`) USING BTREE,
  KEY `manga_time_add` (`manga_time_add`) USING BTREE,
  KEY `manga_time_make` (`manga_time_make`) USING BTREE,
  KEY `manga_lock` (`manga_lock`),
  KEY `manga_score` (`manga_score`),
  KEY `manga_score_all` (`manga_score_all`),
  KEY `manga_score_num` (`manga_score_num`)
) ENGINE=MyISAM AUTO_INCREMENT=1 DEFAULT CHARSET=utf8 COMMENT='漫画表';

-- ----------------------------
-- Table structure for mac_card
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}card`;
CREATE TABLE `{prefix}card` (
  `card_id` int(10) unsigned NOT NULL AUTO_INCREMENT,
  `card_no` varchar(16) NOT NULL DEFAULT '' ,
  `card_pwd` varchar(8) NOT NULL DEFAULT '' ,
  `card_money` smallint(6) unsigned NOT NULL DEFAULT '0' ,
  `card_points` smallint(6) unsigned NOT NULL DEFAULT '0' ,
  `card_use_status` tinyint(1) unsigned NOT NULL DEFAULT '0' ,
  `card_sale_status` tinyint(1) unsigned NOT NULL DEFAULT '0' ,
  `user_id` int(10) unsigned NOT NULL DEFAULT '0' ,
  `card_add_time` int(10) unsigned NOT NULL DEFAULT '0' ,
  `card_use_time` int(10) unsigned NOT NULL DEFAULT '0' ,
  PRIMARY KEY (`card_id`),
  KEY `user_id` (`user_id`) USING BTREE,
  KEY `card_add_time` (`card_add_time`) USING BTREE,
  KEY `card_use_time` (`card_use_time`) USING BTREE,
  KEY `card_no` (`card_no`),
  KEY `card_pwd` (`card_pwd`)
) ENGINE=MyISAM AUTO_INCREMENT=1 DEFAULT CHARSET=utf8 ;

-- ----------------------------
-- Table structure for mac_cash
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}cash`;
CREATE TABLE `{prefix}cash` (
  `cash_id` int(10) unsigned NOT NULL AUTO_INCREMENT,
  `user_id` int(10) unsigned NOT NULL DEFAULT '0',
  `cash_status` tinyint(1) unsigned NOT NULL DEFAULT '0' ,
  `cash_points` smallint(6) unsigned NOT NULL DEFAULT '0',
  `cash_money` decimal(12,2) unsigned NOT NULL DEFAULT '0.00',
  `cash_bank_name` varchar(60) NOT NULL DEFAULT '',
  `cash_bank_no` varchar(30) NOT NULL DEFAULT '',
  `cash_payee_name` varchar(30) NOT NULL DEFAULT '',
  `cash_time` int(10) unsigned NOT NULL DEFAULT '0',
  `cash_time_audit` int(10) unsigned NOT NULL DEFAULT '0',
  PRIMARY KEY (`cash_id`),
  KEY `user_id` (`user_id`),
  KEY `cash_status` (`cash_status`) USING BTREE
) ENGINE=MyISAM AUTO_INCREMENT=1 DEFAULT CHARSET=utf8;

-- ----------------------------
-- Table structure for mac_mall_goods
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}mall_goods`;
CREATE TABLE `{prefix}mall_goods` (
  `mall_goods_id` int(10) unsigned NOT NULL AUTO_INCREMENT,
  `mall_goods_name` varchar(100) NOT NULL DEFAULT '',
  `mall_goods_type` varchar(20) NOT NULL DEFAULT '',
  `mall_goods_points` int(10) unsigned NOT NULL DEFAULT '0',
  `mall_goods_stock` int(10) unsigned NOT NULL DEFAULT '0',
  `mall_goods_status` tinyint(1) unsigned NOT NULL DEFAULT '0',
  `mall_goods_sort` int(10) NOT NULL DEFAULT '0',
  `mall_goods_ext` text NOT NULL,
  `mall_goods_time_add` int(10) unsigned NOT NULL DEFAULT '0',
  `mall_goods_time` int(10) unsigned NOT NULL DEFAULT '0',
  PRIMARY KEY (`mall_goods_id`),
  KEY `mall_goods_type` (`mall_goods_type`),
  KEY `mall_goods_status` (`mall_goods_status`),
  KEY `mall_goods_sort` (`mall_goods_sort`)
) ENGINE=InnoDB AUTO_INCREMENT=1 DEFAULT CHARSET=utf8;

-- ----------------------------
-- Table structure for mac_mall_order
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}mall_order`;
CREATE TABLE `{prefix}mall_order` (
  `mall_order_id` int(10) unsigned NOT NULL AUTO_INCREMENT,
  `user_id` int(10) unsigned NOT NULL DEFAULT '0',
  `mall_goods_id` int(10) unsigned NOT NULL DEFAULT '0',
  `mall_goods_name` varchar(100) NOT NULL DEFAULT '',
  `mall_goods_type` varchar(20) NOT NULL DEFAULT '',
  `mall_order_points` int(10) unsigned NOT NULL DEFAULT '0',
  `mall_order_quantity` int(10) unsigned NOT NULL DEFAULT '1',
  `mall_order_status` tinyint(1) unsigned NOT NULL DEFAULT '0',
  `mall_order_snapshot` text NOT NULL,
  `mall_order_delivery` text NOT NULL,
  `mall_order_remarks` varchar(255) NOT NULL DEFAULT '',
  `mall_order_time` int(10) unsigned NOT NULL DEFAULT '0',
  `mall_order_complete_time` int(10) unsigned NOT NULL DEFAULT '0',
  PRIMARY KEY (`mall_order_id`),
  KEY `user_id` (`user_id`),
  KEY `mall_goods_id` (`mall_goods_id`),
  KEY `mall_goods_type` (`mall_goods_type`),
  KEY `mall_order_status` (`mall_order_status`),
  KEY `mall_order_time` (`mall_order_time`)
) ENGINE=InnoDB AUTO_INCREMENT=1 DEFAULT CHARSET=utf8;

-- ----------------------------
-- Table structure for mac_coupon
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}coupon`;
CREATE TABLE `{prefix}coupon` (
  `coupon_id` int(10) unsigned NOT NULL AUTO_INCREMENT,
  `coupon_name` varchar(100) NOT NULL DEFAULT '',
  `coupon_type` varchar(20) NOT NULL DEFAULT 'amount',
  `coupon_value` decimal(10,2) unsigned NOT NULL DEFAULT '0.00',
  `coupon_min_price` decimal(10,2) unsigned NOT NULL DEFAULT '0.00',
  `coupon_scene` varchar(20) NOT NULL DEFAULT 'all',
  `coupon_target` text NOT NULL,
  `coupon_total` int(10) unsigned NOT NULL DEFAULT '0',
  `coupon_received` int(10) unsigned NOT NULL DEFAULT '0',
  `coupon_used` int(10) unsigned NOT NULL DEFAULT '0',
  `coupon_per_user` int(10) unsigned NOT NULL DEFAULT '1',
  `coupon_start_time` int(10) unsigned NOT NULL DEFAULT '0',
  `coupon_end_time` int(10) unsigned NOT NULL DEFAULT '0',
  `coupon_status` tinyint(1) unsigned NOT NULL DEFAULT '1',
  `coupon_time` int(10) unsigned NOT NULL DEFAULT '0',
  PRIMARY KEY (`coupon_id`),
  KEY `coupon_time` (`coupon_time`)
) ENGINE=InnoDB AUTO_INCREMENT=1 DEFAULT CHARSET=utf8 ;

-- ----------------------------
-- Table structure for mac_coupon_user
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}coupon_user`;
CREATE TABLE `{prefix}coupon_user` (
  `coupon_user_id` int(10) unsigned NOT NULL AUTO_INCREMENT,
  `coupon_id` int(10) unsigned NOT NULL DEFAULT '0',
  `user_id` int(10) unsigned NOT NULL DEFAULT '0',
  `coupon_user_status` tinyint(1) unsigned NOT NULL DEFAULT '0',
  `coupon_user_time` int(10) unsigned NOT NULL DEFAULT '0',
  `coupon_user_use_time` int(10) unsigned NOT NULL DEFAULT '0',
  `order_id` int(10) unsigned NOT NULL DEFAULT '0',
  `order_code` varchar(30) NOT NULL DEFAULT '',
  PRIMARY KEY (`coupon_user_id`),
  UNIQUE KEY `uk_coupon_user` (`coupon_id`,`user_id`),
  KEY `order_code` (`order_code`)
) ENGINE=InnoDB AUTO_INCREMENT=1 DEFAULT CHARSET=utf8 ;

-- ----------------------------
-- Table structure for mac_seckill
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}seckill`;
CREATE TABLE `{prefix}seckill` (
  `seckill_id` int(10) unsigned NOT NULL AUTO_INCREMENT,
  `seckill_name` varchar(100) NOT NULL DEFAULT '',
  `seckill_target_type` varchar(20) NOT NULL DEFAULT 'vip_group',
  `seckill_target_id` int(10) unsigned NOT NULL DEFAULT '0',
  `seckill_target_long` varchar(10) NOT NULL DEFAULT 'month',
  `seckill_origin_points` int(10) unsigned NOT NULL DEFAULT '0',
  `seckill_price_points` int(10) unsigned NOT NULL DEFAULT '0',
  `seckill_total` int(10) unsigned NOT NULL DEFAULT '0',
  `seckill_sold` int(10) unsigned NOT NULL DEFAULT '0',
  `seckill_per_user` int(10) unsigned NOT NULL DEFAULT '1',
  `seckill_start_time` int(10) unsigned NOT NULL DEFAULT '0',
  `seckill_end_time` int(10) unsigned NOT NULL DEFAULT '0',
  `seckill_status` tinyint(1) unsigned NOT NULL DEFAULT '1',
  `seckill_time` int(10) unsigned NOT NULL DEFAULT '0',
  PRIMARY KEY (`seckill_id`),
  KEY `seckill_time` (`seckill_time`)
) ENGINE=InnoDB AUTO_INCREMENT=1 DEFAULT CHARSET=utf8;

-- ----------------------------
-- Table structure for mac_seckill_user
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}seckill_user`;
CREATE TABLE `{prefix}seckill_user` (
  `seckill_user_id` int(10) unsigned NOT NULL AUTO_INCREMENT,
  `seckill_id` int(10) unsigned NOT NULL DEFAULT '0',
  `user_id` int(10) unsigned NOT NULL DEFAULT '0',
  `order_code` varchar(30) NOT NULL DEFAULT '',
  `seckill_user_time` int(10) unsigned NOT NULL DEFAULT '0',
  PRIMARY KEY (`seckill_user_id`),
  UNIQUE KEY `uk_seckill_user` (`seckill_id`,`user_id`),
  KEY `order_code` (`order_code`)
) ENGINE=InnoDB AUTO_INCREMENT=1 DEFAULT CHARSET=utf8;

-- ----------------------------
-- Table structure for mac_cj_content
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}cj_content`;
CREATE TABLE `{prefix}cj_content` (
  `id` int(10) unsigned NOT NULL AUTO_INCREMENT,
  `nodeid` int(10) unsigned NOT NULL DEFAULT '0',
  `status` tinyint(1) unsigned NOT NULL DEFAULT '1',
  `url` char(255) NOT NULL,
  `title` char(100) NOT NULL,
  `data` mediumtext NOT NULL,
  PRIMARY KEY (`id`),
  KEY `nodeid` (`nodeid`),
  KEY `status` (`status`)
) ENGINE=MyISAM AUTO_INCREMENT=1 DEFAULT CHARSET=utf8 ROW_FORMAT=DYNAMIC ;

-- ----------------------------
-- Table structure for mac_cj_history
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}cj_history`;
CREATE TABLE `{prefix}cj_history` (
  `md5` char(32) NOT NULL,
  PRIMARY KEY (`md5`),
  KEY `md5` (`md5`)
) ENGINE=MyISAM DEFAULT CHARSET=utf8 ;

-- ----------------------------
-- Table structure for mac_cj_node
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}cj_node`;
CREATE TABLE `{prefix}cj_node` (
  `nodeid` smallint(6) unsigned NOT NULL AUTO_INCREMENT,
  `name` varchar(20) NOT NULL,
  `lastdate` int(10) unsigned NOT NULL DEFAULT '0',
  `sourcecharset` varchar(8) NOT NULL,
  `sourcetype` tinyint(1) unsigned NOT NULL DEFAULT '0',
  `urlpage` text NOT NULL,
  `pagesize_start` tinyint(3) unsigned NOT NULL DEFAULT '0',
  `pagesize_end` mediumint(8) unsigned NOT NULL DEFAULT '0',
  `page_base` char(255) NOT NULL,
  `par_num` tinyint(3) unsigned NOT NULL DEFAULT '1',
  `url_contain` char(100) NOT NULL,
  `url_except` char(100) NOT NULL,
  `url_start` char(100) NOT NULL DEFAULT '',
  `url_end` char(100) NOT NULL DEFAULT '',
  `title_rule` char(100) NOT NULL,
  `title_html_rule` text NOT NULL,
  `type_rule` char(100) NOT NULL,
  `type_html_rule` text NOT NULL,
  `content_rule` char(100) NOT NULL,
  `content_html_rule` text NOT NULL,
  `content_page_start` char(100) NOT NULL,
  `content_page_end` char(100) NOT NULL,
  `content_page_rule` tinyint(1) unsigned NOT NULL DEFAULT '0',
  `content_page` tinyint(1) unsigned NOT NULL DEFAULT '0',
  `content_nextpage` char(100) NOT NULL,
  `down_attachment` tinyint(1) unsigned NOT NULL DEFAULT '0',
  `watermark` tinyint(1) unsigned NOT NULL DEFAULT '0',
  `coll_order` tinyint(3) unsigned NOT NULL DEFAULT '0',
  `customize_config` text NOT NULL,
  `program_config` text NOT NULL,
  `mid` tinyint(1) unsigned NOT NULL DEFAULT '1' ,
  PRIMARY KEY (`nodeid`)
) ENGINE=MyISAM AUTO_INCREMENT=1 DEFAULT CHARSET=utf8 ROW_FORMAT=DYNAMIC ;

-- ----------------------------
-- Table structure for mac_collect
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}collect`;
CREATE TABLE `{prefix}collect` (
  `collect_id` int(10) unsigned NOT NULL AUTO_INCREMENT,
  `collect_name` varchar(30) NOT NULL DEFAULT '' ,
  `collect_url` varchar(255) NOT NULL DEFAULT '' ,
  `collect_type` tinyint(1) unsigned NOT NULL DEFAULT '1' ,
  `collect_mid` tinyint(1) unsigned NOT NULL DEFAULT '1' ,
  `collect_appid` varchar(30) NOT NULL DEFAULT '' ,
  `collect_appkey` varchar(30) NOT NULL DEFAULT '' ,
  `collect_param` varchar(100) NOT NULL DEFAULT '' ,
  `collect_filter` tinyint(1) unsigned NOT NULL DEFAULT '0' ,
  `collect_filter_from` varchar(255) NOT NULL DEFAULT '' ,
  `collect_filter_year` VARCHAR(255) NOT NULL DEFAULT '' COMMENT '采集时，过滤年份',
  `collect_opt` tinyint(1) unsigned NOT NULL DEFAULT '0' ,
  `collect_sync_pic_opt` tinyint(1) unsigned NOT NULL DEFAULT '0' COMMENT '同步图片选项，0-跟随全局，1-开启，2-关闭',
  PRIMARY KEY (`collect_id`)
) ENGINE=MyISAM AUTO_INCREMENT=1 DEFAULT CHARSET=utf8 ;

-- ----------------------------
-- Table structure for mac_comment
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}comment`;
CREATE TABLE `{prefix}comment` (
  `comment_id` int(10) unsigned NOT NULL AUTO_INCREMENT,
  `comment_mid` tinyint(1) unsigned NOT NULL DEFAULT '1' ,
  `comment_rid` int(10) unsigned NOT NULL DEFAULT '0' ,
  `comment_pid` int(10) unsigned NOT NULL DEFAULT '0' ,
  `user_id` int(10) unsigned NOT NULL DEFAULT '0' ,
  `comment_status` tinyint(1) unsigned NOT NULL DEFAULT '1' ,
  `comment_name` varchar(60) NOT NULL DEFAULT '' ,
  `comment_ip` int(10) unsigned NOT NULL DEFAULT '0' ,
  `comment_time` int(10) unsigned NOT NULL DEFAULT '0',
  `comment_content` varchar(255) NOT NULL DEFAULT '',
  `comment_score` tinyint(3) unsigned NOT NULL DEFAULT '0' COMMENT '影评分值(1-10)，0表示普通评论',
  `comment_danmaku_episode` smallint unsigned DEFAULT NULL,
  `comment_danmaku_time` double unsigned NOT NULL DEFAULT 0,
  `comment_danmaku_mode` tinyint unsigned NOT NULL DEFAULT 0,
  `comment_danmaku_color` varchar(10) NOT NULL DEFAULT '',
  `comment_up` mediumint(8) unsigned NOT NULL DEFAULT '0' ,
  `comment_down` mediumint(8) unsigned NOT NULL DEFAULT '0' ,
  `comment_reply` mediumint(8) unsigned NOT NULL DEFAULT '0' ,
  `comment_report` mediumint(8) unsigned NOT NULL DEFAULT '0' ,
  PRIMARY KEY (`comment_id`),
  KEY `comment_mid` (`comment_mid`) USING BTREE,
  KEY `comment_rid` (`comment_rid`) USING BTREE,
  KEY `comment_time` (`comment_time`) USING BTREE,
  KEY `comment_pid` (`comment_pid`),
  KEY `comment_score` (`comment_score`),
  KEY `user_id` (`user_id`),
  KEY `comment_reply` (`comment_reply`)
) ENGINE=MyISAM AUTO_INCREMENT=1 DEFAULT CHARSET=utf8 ;

-- ----------------------------
-- Table structure for mac_gbook
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}gbook`;
CREATE TABLE `{prefix}gbook` (
  `gbook_id` int(10) unsigned NOT NULL AUTO_INCREMENT,
  `gbook_rid` int(10) unsigned NOT NULL DEFAULT '0' ,
  `gbook_mid` tinyint(1) unsigned NOT NULL DEFAULT '1' ,
  `gbook_pid` int(10) unsigned NOT NULL DEFAULT '0' ,
  `user_id` int(10) unsigned NOT NULL DEFAULT '0' ,
  `gbook_status` tinyint(1) unsigned NOT NULL DEFAULT '1' ,
  `gbook_name` varchar(60) NOT NULL DEFAULT '' ,
  `gbook_ip` int(10) unsigned NOT NULL DEFAULT '0' ,
  `gbook_time` int(10) unsigned NOT NULL DEFAULT '0' ,
  `gbook_reply_time` int(10) unsigned NOT NULL DEFAULT '0' ,
  `gbook_content` varchar(255) NOT NULL DEFAULT '' ,
  `gbook_up` mediumint(8) unsigned NOT NULL DEFAULT '0' ,
  `gbook_down` mediumint(8) unsigned NOT NULL DEFAULT '0' ,
  `gbook_reply` varchar(255) NOT NULL DEFAULT '' ,
  PRIMARY KEY (`gbook_id`),
  KEY `gbook_rid` (`gbook_rid`) USING BTREE,
  KEY `gbook_time` (`gbook_time`) USING BTREE,
  KEY `gbook_reply_time` (`gbook_reply_time`) USING BTREE,
  KEY `user_id` (`user_id`),
  KEY `gbook_reply` (`gbook_reply`)
) ENGINE=MyISAM AUTO_INCREMENT=1 DEFAULT CHARSET=utf8 ;

-- ----------------------------
-- Table structure for mac_group
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}group`;
CREATE TABLE `{prefix}group` (
  `group_id` smallint(6) NOT NULL AUTO_INCREMENT,
  `group_name` varchar(30) NOT NULL DEFAULT '' ,
  `group_status` tinyint(1) unsigned NOT NULL DEFAULT '1' ,
  `group_type` text NOT NULL,
  `group_popedom` text NOT NULL,
  `group_points_day` smallint(6) unsigned NOT NULL DEFAULT '0' ,
  `group_points_week` smallint(6) NOT NULL DEFAULT '0' ,
  `group_points_month` smallint(6) unsigned NOT NULL DEFAULT '0' ,
  `group_points_year` smallint(6) unsigned NOT NULL DEFAULT '0' ,
  `group_points_free` tinyint(1) unsigned NOT NULL DEFAULT '0' ,
  `group_activity_points_day` int(10) unsigned NOT NULL DEFAULT '0' ,
  `group_activity_points_week` int(10) unsigned NOT NULL DEFAULT '0' ,
  `group_activity_points_month` int(10) unsigned NOT NULL DEFAULT '0' ,
  `group_activity_points_year` int(10) unsigned NOT NULL DEFAULT '0' ,
  `group_activity_start_time_day` int(10) unsigned NOT NULL DEFAULT '0' ,
  `group_activity_start_time_week` int(10) unsigned NOT NULL DEFAULT '0' ,
  `group_activity_start_time_month` int(10) unsigned NOT NULL DEFAULT '0' ,
  `group_activity_start_time_year` int(10) unsigned NOT NULL DEFAULT '0' ,
  `group_activity_end_time_day` int(10) unsigned NOT NULL DEFAULT '0' ,
  `group_activity_end_time_week` int(10) unsigned NOT NULL DEFAULT '0' ,
  `group_activity_end_time_month` int(10) unsigned NOT NULL DEFAULT '0' ,
  `group_activity_end_time_year` int(10) unsigned NOT NULL DEFAULT '0' ,
  PRIMARY KEY (`group_id`),
  KEY `group_status` (`group_status`)
) ENGINE=InnoDB AUTO_INCREMENT=4 DEFAULT CHARSET=utf8 ;

INSERT INTO `{prefix}group` VALUES ('1', '游客', '1', ',1,6,7,8,9,10,11,12,2,13,14,15,16,3,4,5,17,18,', '{\"1\":{\"1\":\"1\",\"2\":\"2\",\"3\":\"3\",\"4\":\"4\",\"5\":\"5\"},\"6\":{\"1\":\"1\",\"2\":\"2\",\"3\":\"3\",\"4\":\"4\",\"5\":\"5\"},\"7\":{\"1\":\"1\",\"2\":\"2\",\"3\":\"3\",\"4\":\"4\",\"5\":\"5\"},\"8\":{\"1\":\"1\",\"2\":\"2\",\"3\":\"3\",\"4\":\"4\",\"5\":\"5\"},\"9\":{\"1\":\"1\",\"2\":\"2\",\"3\":\"3\",\"4\":\"4\",\"5\":\"5\"},\"10\":{\"1\":\"1\",\"2\":\"2\",\"3\":\"3\",\"4\":\"4\",\"5\":\"5\"},\"11\":{\"1\":\"1\",\"2\":\"2\",\"3\":\"3\",\"4\":\"4\",\"5\":\"5\"},\"12\":{\"1\":\"1\",\"2\":\"2\",\"3\":\"3\",\"4\":\"4\",\"5\":\"5\"},\"2\":{\"1\":\"1\",\"2\":\"2\",\"3\":\"3\",\"4\":\"4\",\"5\":\"5\"},\"13\":{\"1\":\"1\",\"2\":\"2\",\"3\":\"3\",\"4\":\"4\",\"5\":\"5\"},\"14\":{\"1\":\"1\",\"2\":\"2\",\"3\":\"3\",\"4\":\"4\",\"5\":\"5\"},\"15\":{\"1\":\"1\",\"2\":\"2\",\"3\":\"3\",\"4\":\"4\",\"5\":\"5\"},\"16\":{\"1\":\"1\",\"2\":\"2\",\"3\":\"3\",\"4\":\"4\",\"5\":\"5\"},\"3\":{\"1\":\"1\",\"2\":\"2\",\"3\":\"3\",\"4\":\"4\",\"5\":\"5\"},\"4\":{\"1\":\"1\",\"2\":\"2\",\"3\":\"3\",\"4\":\"4\",\"5\":\"5\"},\"5\":{\"1\":\"1\",\"2\":\"2\"},\"17\":{\"1\":\"1\",\"2\":\"2\"},\"18\":{\"1\":\"1\",\"2\":\"2\"}}', '0', '0', '0', '0', '0', '0', '0', '0', '0', '0', '0', '0', '0', '0', '0', '0', '0');
INSERT INTO `{prefix}group` VALUES ('3', 'VIP会员', '1', ',1,6,7,8,9,10,11,12,2,13,14,15,16,3,4,5,17,18,', '{\"1\":{\"1\":\"1\",\"2\":\"2\",\"3\":\"3\",\"4\":\"4\",\"5\":\"5\"},\"6\":{\"1\":\"1\",\"2\":\"2\",\"3\":\"3\",\"4\":\"4\",\"5\":\"5\"},\"7\":{\"1\":\"1\",\"2\":\"2\",\"3\":\"3\",\"4\":\"4\",\"5\":\"5\"},\"8\":{\"1\":\"1\",\"2\":\"2\",\"3\":\"3\",\"4\":\"4\",\"5\":\"5\"},\"9\":{\"1\":\"1\",\"2\":\"2\",\"3\":\"3\",\"4\":\"4\",\"5\":\"5\"},\"10\":{\"1\":\"1\",\"2\":\"2\",\"3\":\"3\",\"4\":\"4\",\"5\":\"5\"},\"11\":{\"1\":\"1\",\"2\":\"2\",\"3\":\"3\",\"4\":\"4\",\"5\":\"5\"},\"12\":{\"1\":\"1\",\"2\":\"2\",\"3\":\"3\",\"4\":\"4\",\"5\":\"5\"},\"2\":{\"1\":\"1\",\"2\":\"2\",\"3\":\"3\",\"4\":\"4\",\"5\":\"5\"},\"13\":{\"1\":\"1\",\"2\":\"2\",\"3\":\"3\",\"4\":\"4\",\"5\":\"5\"},\"14\":{\"1\":\"1\",\"2\":\"2\",\"3\":\"3\",\"4\":\"4\",\"5\":\"5\"},\"15\":{\"1\":\"1\",\"2\":\"2\",\"3\":\"3\",\"4\":\"4\",\"5\":\"5\"},\"16\":{\"1\":\"1\",\"2\":\"2\",\"3\":\"3\",\"4\":\"4\",\"5\":\"5\"},\"3\":{\"1\":\"1\",\"2\":\"2\",\"3\":\"3\",\"4\":\"4\",\"5\":\"5\"},\"4\":{\"1\":\"1\",\"2\":\"2\",\"3\":\"3\",\"4\":\"4\",\"5\":\"5\"},\"5\":{\"1\":\"1\",\"2\":\"2\"},\"17\":{\"1\":\"1\",\"2\":\"2\"},\"18\":{\"1\":\"1\",\"2\":\"2\"}}', '10', '70', '300', '3600', '0', '0', '0', '0', '0', '0', '0', '0', '0', '0', '0', '0', '0');



-- ----------------------------
-- Table structure for mac_link
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}link`;
CREATE TABLE `{prefix}link` (
  `link_id` smallint(6) unsigned NOT NULL AUTO_INCREMENT,
  `link_type` tinyint(1) unsigned NOT NULL DEFAULT '0' ,
  `link_name` varchar(60) NOT NULL DEFAULT '' ,
  `link_sort` smallint(6) NOT NULL DEFAULT '0' ,
  `link_add_time` int(10) unsigned NOT NULL DEFAULT '0' ,
  `link_time` int(10) unsigned NOT NULL DEFAULT '0' ,
  `link_url` varchar(255) NOT NULL DEFAULT '' ,
  `link_logo` varchar(255) NOT NULL DEFAULT '' ,
  PRIMARY KEY (`link_id`),
  KEY `link_sort` (`link_sort`) USING BTREE,
  KEY `link_type` (`link_type`) USING BTREE,
  KEY `link_add_time` (`link_add_time`),
  KEY `link_time` (`link_time`)
) ENGINE=MyISAM AUTO_INCREMENT=1 DEFAULT CHARSET=utf8 ;

-- ----------------------------
-- Table structure for mac_msg
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}msg`;
CREATE TABLE `{prefix}msg` (
  `msg_id` int(10) unsigned NOT NULL AUTO_INCREMENT,
  `user_id` int(10) unsigned NOT NULL DEFAULT '0',
  `msg_type` tinyint(1) unsigned NOT NULL DEFAULT '0',
  `msg_status` tinyint(1) unsigned NOT NULL DEFAULT '0',
  `msg_to` varchar(30) NOT NULL DEFAULT '',
  `msg_code` varchar(10) NOT NULL DEFAULT '',
  `msg_content` varchar(255) NOT NULL DEFAULT '',
  `msg_time` int(10) unsigned NOT NULL DEFAULT '0',
  PRIMARY KEY (`msg_id`),
  KEY `msg_code` (`msg_code`),
  KEY `msg_time` (`msg_time`),
  KEY `user_id` (`user_id`)
) ENGINE=MyISAM AUTO_INCREMENT=1 DEFAULT CHARSET=utf8;

-- ----------------------------
-- Table structure for mac_notify
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}notify`;
CREATE TABLE `{prefix}notify` (
  `notify_id` int(10) unsigned NOT NULL AUTO_INCREMENT,
  `user_id` int(10) unsigned NOT NULL DEFAULT '0',
  `notify_type` varchar(20) NOT NULL DEFAULT '',
  `notify_title` varchar(255) NOT NULL DEFAULT '',
  `notify_content` text,
  `notify_read` tinyint(1) unsigned NOT NULL DEFAULT '0',
  `notify_time` int(10) unsigned NOT NULL DEFAULT '0',
  `notify_link` varchar(255) NOT NULL DEFAULT '',
  `notify_display` varchar(20) NOT NULL DEFAULT 'center' COMMENT 'center/banner/marquee',
  `notify_position` varchar(10) NOT NULL DEFAULT 'top' COMMENT 'top/bottom',
  PRIMARY KEY (`notify_id`),
  KEY `user_read` (`user_id`,`notify_read`),
  KEY `notify_time` (`notify_time`),
  KEY `notify_type` (`notify_type`)
) ENGINE=InnoDB AUTO_INCREMENT=1 DEFAULT CHARSET=utf8;

-- ----------------------------
-- Table structure for mac_notify_read
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}notify_read`;
CREATE TABLE `{prefix}notify_read` (
  `user_id` int(10) unsigned NOT NULL DEFAULT '0',
  `notify_id` int(10) unsigned NOT NULL DEFAULT '0',
  `read_time` int(10) unsigned NOT NULL DEFAULT '0',
  PRIMARY KEY (`user_id`,`notify_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8;

-- ----------------------------
-- Table structure for mac_push_subscription
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}push_subscription`;
CREATE TABLE `{prefix}push_subscription` (
  `subscription_id` int(10) unsigned NOT NULL AUTO_INCREMENT,
  `user_id` int(10) unsigned NOT NULL DEFAULT '0',
  `endpoint` varchar(512) NOT NULL DEFAULT '',
  `p256dh` varchar(255) NOT NULL DEFAULT '',
  `auth` varchar(255) NOT NULL DEFAULT '',
  `user_agent` varchar(255) NOT NULL DEFAULT '',
  `create_time` int(10) unsigned NOT NULL DEFAULT '0',
  `update_time` int(10) unsigned NOT NULL DEFAULT '0',
  PRIMARY KEY (`subscription_id`),
  UNIQUE KEY `user_endpoint` (`user_id`,`endpoint`(191)),
  KEY `user_id` (`user_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8;

-- ----------------------------
-- Table structure for mac_push_queue
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}push_queue`;
CREATE TABLE `{prefix}push_queue` (
  `queue_id` int(10) unsigned NOT NULL AUTO_INCREMENT,
  `title` varchar(255) NOT NULL DEFAULT '',
  `body` varchar(255) NOT NULL DEFAULT '',
  `url` varchar(512) NOT NULL DEFAULT '',
  `icon` varchar(255) NOT NULL DEFAULT '',
  `sent` int(10) unsigned NOT NULL DEFAULT '0',
  `failed` int(10) unsigned NOT NULL DEFAULT '0',
  `last_id` int(10) unsigned NOT NULL DEFAULT '0',
  `status` tinyint(1) NOT NULL DEFAULT '0',
  `create_time` int(10) unsigned NOT NULL DEFAULT '0',
  `update_time` int(10) unsigned NOT NULL DEFAULT '0',
  PRIMARY KEY (`queue_id`),
  KEY `status` (`status`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8;

-- ----------------------------
-- Table structure for mac_order
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}order`;
CREATE TABLE `{prefix}order` (
  `order_id` int(10) unsigned NOT NULL AUTO_INCREMENT ,
  `user_id` int(10) unsigned NOT NULL DEFAULT '0' ,
  `order_status` tinyint(1) unsigned NOT NULL DEFAULT '0' ,
  `order_code` varchar(30) NOT NULL DEFAULT '' ,
  `order_price` decimal(12,2) unsigned NOT NULL DEFAULT '0.00' ,
  `order_time` int(10) unsigned NOT NULL DEFAULT '0' ,
  `order_points` mediumint(8) unsigned NOT NULL DEFAULT '0' ,
  `order_pay_type` varchar(10) NOT NULL DEFAULT '' ,
  `order_pay_time` int(10) unsigned NOT NULL DEFAULT '0' ,
  `order_remarks` text NOT NULL ,
  PRIMARY KEY (`order_id`),
  KEY `order_code` (`order_code`) USING BTREE,
  KEY `user_id` (`user_id`) USING BTREE,
  KEY `order_time` (`order_time`) USING BTREE
) ENGINE=InnoDB AUTO_INCREMENT=1 DEFAULT CHARSET=utf8 ;

-- ----------------------------
-- Table structure for mac_plog
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}plog`;
CREATE TABLE `{prefix}plog` (
  `plog_id` int(10) unsigned NOT NULL AUTO_INCREMENT,
  `user_id` int(10) unsigned NOT NULL DEFAULT '0',
  `user_id_1` int(10) NOT NULL DEFAULT '0',
  `plog_type` tinyint(1) unsigned NOT NULL DEFAULT '1',
  `plog_points` smallint(6) unsigned NOT NULL DEFAULT '0',
  `plog_time` int(10) unsigned NOT NULL DEFAULT '0',
  `plog_remarks` varchar(100) NOT NULL DEFAULT '',
  PRIMARY KEY (`plog_id`),
  KEY `user_id` (`user_id`),
  KEY `plog_type` (`plog_type`) USING BTREE
) ENGINE=InnoDB AUTO_INCREMENT=1 DEFAULT CHARSET=utf8;

-- ----------------------------
-- Table structure for mac_admin_audit_log
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}admin_audit_log`;
CREATE TABLE `{prefix}admin_audit_log` (
  `audit_id` int(10) unsigned NOT NULL AUTO_INCREMENT,
  `admin_id` int(10) unsigned NOT NULL DEFAULT '0',
  `admin_name` varchar(60) NOT NULL DEFAULT '',
  `audit_time` int(10) unsigned NOT NULL DEFAULT '0',
  `audit_ip` varchar(45) NOT NULL DEFAULT '',
  `audit_method` varchar(10) NOT NULL DEFAULT '',
  `audit_route` varchar(128) NOT NULL DEFAULT '',
  `audit_uri` varchar(2048) NOT NULL DEFAULT '',
  `audit_http_code` smallint(5) unsigned NOT NULL DEFAULT '0',
  `audit_payload` mediumtext,
  PRIMARY KEY (`audit_id`),
  KEY `idx_admin_time` (`admin_id`,`audit_time`),
  KEY `idx_time` (`audit_time`),
  KEY `idx_route` (`audit_route`(64))
) ENGINE=MyISAM AUTO_INCREMENT=1 DEFAULT CHARSET=utf8;

-- ----------------------------
-- Table structure for mac_role
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}role`;
CREATE TABLE `{prefix}role` (
  `role_id` int(10) unsigned NOT NULL AUTO_INCREMENT,
  `role_rid` int(10) unsigned NOT NULL DEFAULT '0' ,
  `role_name` varchar(255) NOT NULL DEFAULT '' ,
  `role_en` varchar(255) NOT NULL DEFAULT '' ,
  `role_status` tinyint(1) unsigned NOT NULL DEFAULT '0' ,
  `role_lock` tinyint(1) unsigned NOT NULL DEFAULT '0' ,
  `role_letter` char(1) NOT NULL DEFAULT '' ,
  `role_color` varchar(6) NOT NULL DEFAULT '' ,
  `role_actor` varchar(255) NOT NULL DEFAULT '' ,
  `role_remarks` varchar(100) NOT NULL DEFAULT '',
  `role_pic` varchar(1024) NOT NULL DEFAULT '' ,
  `role_sort` smallint(6) unsigned NOT NULL DEFAULT '0' ,
  `role_level` tinyint(1) unsigned NOT NULL DEFAULT '0' ,
  `role_time` int(10) unsigned NOT NULL DEFAULT '0' ,
  `role_time_add` int(10) unsigned NOT NULL DEFAULT '0' ,
  `role_time_hits` int(10) unsigned NOT NULL DEFAULT '0' ,
  `role_time_make` int(10) unsigned NOT NULL DEFAULT '0' ,
  `role_hits` mediumint(8) unsigned NOT NULL DEFAULT '0' ,
  `role_hits_day` mediumint(8) unsigned NOT NULL DEFAULT '0' ,
  `role_hits_week` mediumint(8) unsigned NOT NULL DEFAULT '0' ,
  `role_hits_month` mediumint(8) unsigned NOT NULL DEFAULT '0' ,
  `role_score` decimal(3,1) unsigned NOT NULL DEFAULT '0.0',
  `role_score_all` mediumint(8) unsigned NOT NULL DEFAULT '0',
  `role_score_num` mediumint(8) unsigned NOT NULL DEFAULT '0',
  `role_up` mediumint(8) unsigned NOT NULL DEFAULT '0' ,
  `role_down` mediumint(8) unsigned NOT NULL DEFAULT '0' ,
  `role_tpl` varchar(30) NOT NULL DEFAULT '' ,
  `role_jumpurl` varchar(150) NOT NULL DEFAULT '' ,
  `role_content` text NOT NULL  ,
  PRIMARY KEY (`role_id`),
  KEY `role_rid` (`role_rid`),
  KEY `role_name` (`role_name`),
  KEY `role_en` (`role_en`),
  KEY `role_letter` (`role_letter`),
  KEY `role_actor` (`role_actor`),
  KEY `role_level` (`role_level`),
  KEY `role_time` (`role_time`),
  KEY `role_time_add` (`role_time_add`),
  KEY `role_score` (`role_score`),
  KEY `role_score_all` (`role_score_all`),
  KEY `role_score_num` (`role_score_num`),
  KEY `role_up` (`role_up`),
  KEY `role_down` (`role_down`)
) ENGINE=MyISAM AUTO_INCREMENT=1 DEFAULT CHARSET=utf8 ;

-- ----------------------------
-- Table structure for mac_topic
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}topic`;
CREATE TABLE `{prefix}topic` (
  `topic_id` smallint(6) unsigned NOT NULL AUTO_INCREMENT,
  `topic_name` varchar(255) NOT NULL DEFAULT '' ,
  `topic_en` varchar(255) NOT NULL DEFAULT '' ,
  `topic_sub` varchar(255) NOT NULL DEFAULT '' ,
  `topic_status` tinyint(1) unsigned NOT NULL DEFAULT '1' ,
  `topic_sort` smallint(6) unsigned NOT NULL DEFAULT '0' ,
  `topic_letter` char(1) NOT NULL DEFAULT '' ,
  `topic_color` varchar(6) NOT NULL DEFAULT '' ,
  `topic_tpl` varchar(30) NOT NULL DEFAULT '' ,
  `topic_type` varchar(255) NOT NULL DEFAULT '' ,
  `topic_pic` varchar(1024) NOT NULL DEFAULT '',
  `topic_pic_thumb` varchar(1024) NOT NULL DEFAULT '',
  `topic_pic_slide` varchar(1024) NOT NULL DEFAULT '',
  `topic_key` varchar(255) NOT NULL DEFAULT '' ,
  `topic_des` varchar(255) NOT NULL DEFAULT '' ,
  `topic_title` varchar(255) NOT NULL DEFAULT '' ,
  `topic_blurb` varchar(255) NOT NULL DEFAULT '' ,
  `topic_remarks` varchar(100) NOT NULL DEFAULT '' ,
  `topic_level` tinyint(1) unsigned NOT NULL DEFAULT '0' ,
  `topic_up` mediumint(8) unsigned NOT NULL DEFAULT '0' ,
  `topic_down` mediumint(8) unsigned NOT NULL DEFAULT '0' ,
  `topic_score` decimal(3,1) unsigned NOT NULL DEFAULT '0.0' ,
  `topic_score_all` mediumint(8) unsigned NOT NULL DEFAULT '0' ,
  `topic_score_num` mediumint(8) unsigned NOT NULL DEFAULT '0' ,
  `topic_hits` mediumint(8) unsigned NOT NULL DEFAULT '0' ,
  `topic_hits_day` mediumint(8) unsigned NOT NULL DEFAULT '0' ,
  `topic_hits_week` mediumint(8) unsigned NOT NULL DEFAULT '0' ,
  `topic_hits_month` mediumint(8) unsigned NOT NULL DEFAULT '0' ,
  `topic_time` int(10) unsigned NOT NULL DEFAULT '0' ,
  `topic_time_add` int(10) unsigned NOT NULL DEFAULT '0' ,
  `topic_time_hits` int(10) unsigned NOT NULL DEFAULT '0' ,
  `topic_time_make` int(10) unsigned NOT NULL DEFAULT '0' ,
  `topic_tag` varchar(255) NOT NULL DEFAULT '' ,
  `topic_rel_vod` text NOT NULL,
  `topic_rel_art` text NOT NULL,
  `topic_content` text NOT NULL,
  `topic_extend` text NOT NULL,
  PRIMARY KEY (`topic_id`),
  KEY `topic_sort` (`topic_sort`) USING BTREE,
  KEY `topic_level` (`topic_level`) USING BTREE,
  KEY `topic_score` (`topic_score`) USING BTREE,
  KEY `topic_score_all` (`topic_score_all`) USING BTREE,
  KEY `topic_score_num` (`topic_score_num`) USING BTREE,
  KEY `topic_hits` (`topic_hits`) USING BTREE,
  KEY `topic_hits_day` (`topic_hits_day`) USING BTREE,
  KEY `topic_hits_week` (`topic_hits_week`) USING BTREE,
  KEY `topic_hits_month` (`topic_hits_month`) USING BTREE,
  KEY `topic_time_add` (`topic_time_add`) USING BTREE,
  KEY `topic_time` (`topic_time`) USING BTREE,
  KEY `topic_time_hits` (`topic_time_hits`) USING BTREE,
  KEY `topic_name` (`topic_name`),
  KEY `topic_en` (`topic_en`),
  KEY `topic_up` (`topic_up`),
  KEY `topic_down` (`topic_down`)
) ENGINE=MyISAM AUTO_INCREMENT=1 DEFAULT CHARSET=utf8 ;

-- ----------------------------
-- Table structure for module type tables (each module has independent type IDs)
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}vod_type`;
CREATE TABLE `{prefix}vod_type` (
  `type_id` smallint(6) unsigned NOT NULL AUTO_INCREMENT,
  `type_name` varchar(60) NOT NULL DEFAULT '',
  `type_en` varchar(60) NOT NULL DEFAULT '',
  `type_sort` smallint(6) unsigned NOT NULL DEFAULT '0',
  `type_mid` smallint(6) unsigned NOT NULL DEFAULT '1',
  `type_pid` smallint(6) unsigned NOT NULL DEFAULT '0',
  `type_status` tinyint(1) unsigned NOT NULL DEFAULT '1',
  `type_tpl` varchar(30) NOT NULL DEFAULT '',
  `type_tpl_list` varchar(30) NOT NULL DEFAULT '',
  `type_tpl_detail` varchar(30) NOT NULL DEFAULT '',
  `type_tpl_play` varchar(30) NOT NULL DEFAULT '',
  `type_tpl_down` varchar(30) NOT NULL DEFAULT '',
  `type_key` varchar(255) NOT NULL DEFAULT '',
  `type_des` varchar(255) NOT NULL DEFAULT '',
  `type_title` varchar(255) NOT NULL DEFAULT '',
  `type_union` varchar(255) NOT NULL DEFAULT '',
  `type_extend` text NOT NULL,
  `type_logo` varchar(255) NOT NULL DEFAULT '',
  `type_pic` varchar(1024) NOT NULL DEFAULT '',
  `type_jumpurl` varchar(150) NOT NULL DEFAULT '',
  PRIMARY KEY (`type_id`),
  KEY `type_sort` (`type_sort`),
  KEY `type_pid` (`type_pid`),
  KEY `type_name` (`type_name`),
  KEY `type_en` (`type_en`),
  KEY `type_mid` (`type_mid`)
) ENGINE=MyISAM AUTO_INCREMENT=1 DEFAULT CHARSET=utf8;

DROP TABLE IF EXISTS `{prefix}art_type`;
CREATE TABLE `{prefix}art_type` (
  `type_id` smallint(6) unsigned NOT NULL AUTO_INCREMENT,
  `type_name` varchar(60) NOT NULL DEFAULT '',
  `type_en` varchar(60) NOT NULL DEFAULT '',
  `type_sort` smallint(6) unsigned NOT NULL DEFAULT '0',
  `type_mid` smallint(6) unsigned NOT NULL DEFAULT '2',
  `type_pid` smallint(6) unsigned NOT NULL DEFAULT '0',
  `type_status` tinyint(1) unsigned NOT NULL DEFAULT '1',
  `type_tpl` varchar(30) NOT NULL DEFAULT '',
  `type_tpl_list` varchar(30) NOT NULL DEFAULT '',
  `type_tpl_detail` varchar(30) NOT NULL DEFAULT '',
  `type_tpl_play` varchar(30) NOT NULL DEFAULT '',
  `type_tpl_down` varchar(30) NOT NULL DEFAULT '',
  `type_key` varchar(255) NOT NULL DEFAULT '',
  `type_des` varchar(255) NOT NULL DEFAULT '',
  `type_title` varchar(255) NOT NULL DEFAULT '',
  `type_union` varchar(255) NOT NULL DEFAULT '',
  `type_extend` text NOT NULL,
  `type_logo` varchar(255) NOT NULL DEFAULT '',
  `type_pic` varchar(1024) NOT NULL DEFAULT '',
  `type_jumpurl` varchar(150) NOT NULL DEFAULT '',
  PRIMARY KEY (`type_id`),
  KEY `type_sort` (`type_sort`),
  KEY `type_pid` (`type_pid`),
  KEY `type_name` (`type_name`),
  KEY `type_en` (`type_en`),
  KEY `type_mid` (`type_mid`)
) ENGINE=MyISAM AUTO_INCREMENT=1 DEFAULT CHARSET=utf8;

DROP TABLE IF EXISTS `{prefix}actor_type`;
CREATE TABLE `{prefix}actor_type` (
  `type_id` smallint(6) unsigned NOT NULL AUTO_INCREMENT,
  `type_name` varchar(60) NOT NULL DEFAULT '',
  `type_en` varchar(60) NOT NULL DEFAULT '',
  `type_sort` smallint(6) unsigned NOT NULL DEFAULT '0',
  `type_mid` smallint(6) unsigned NOT NULL DEFAULT '8',
  `type_pid` smallint(6) unsigned NOT NULL DEFAULT '0',
  `type_status` tinyint(1) unsigned NOT NULL DEFAULT '1',
  `type_tpl` varchar(30) NOT NULL DEFAULT '',
  `type_tpl_list` varchar(30) NOT NULL DEFAULT '',
  `type_tpl_detail` varchar(30) NOT NULL DEFAULT '',
  `type_tpl_play` varchar(30) NOT NULL DEFAULT '',
  `type_tpl_down` varchar(30) NOT NULL DEFAULT '',
  `type_key` varchar(255) NOT NULL DEFAULT '',
  `type_des` varchar(255) NOT NULL DEFAULT '',
  `type_title` varchar(255) NOT NULL DEFAULT '',
  `type_union` varchar(255) NOT NULL DEFAULT '',
  `type_extend` text NOT NULL,
  `type_logo` varchar(255) NOT NULL DEFAULT '',
  `type_pic` varchar(1024) NOT NULL DEFAULT '',
  `type_jumpurl` varchar(150) NOT NULL DEFAULT '',
  PRIMARY KEY (`type_id`),
  KEY `type_sort` (`type_sort`),
  KEY `type_pid` (`type_pid`),
  KEY `type_name` (`type_name`),
  KEY `type_en` (`type_en`),
  KEY `type_mid` (`type_mid`)
) ENGINE=MyISAM AUTO_INCREMENT=1 DEFAULT CHARSET=utf8;

DROP TABLE IF EXISTS `{prefix}role_type`;
CREATE TABLE `{prefix}role_type` (
  `type_id` smallint(6) unsigned NOT NULL AUTO_INCREMENT,
  `type_name` varchar(60) NOT NULL DEFAULT '',
  `type_en` varchar(60) NOT NULL DEFAULT '',
  `type_sort` smallint(6) unsigned NOT NULL DEFAULT '0',
  `type_mid` smallint(6) unsigned NOT NULL DEFAULT '9',
  `type_pid` smallint(6) unsigned NOT NULL DEFAULT '0',
  `type_status` tinyint(1) unsigned NOT NULL DEFAULT '1',
  `type_tpl` varchar(30) NOT NULL DEFAULT '',
  `type_tpl_list` varchar(30) NOT NULL DEFAULT '',
  `type_tpl_detail` varchar(30) NOT NULL DEFAULT '',
  `type_tpl_play` varchar(30) NOT NULL DEFAULT '',
  `type_tpl_down` varchar(30) NOT NULL DEFAULT '',
  `type_key` varchar(255) NOT NULL DEFAULT '',
  `type_des` varchar(255) NOT NULL DEFAULT '',
  `type_title` varchar(255) NOT NULL DEFAULT '',
  `type_union` varchar(255) NOT NULL DEFAULT '',
  `type_extend` text NOT NULL,
  `type_logo` varchar(255) NOT NULL DEFAULT '',
  `type_pic` varchar(1024) NOT NULL DEFAULT '',
  `type_jumpurl` varchar(150) NOT NULL DEFAULT '',
  PRIMARY KEY (`type_id`),
  KEY `type_sort` (`type_sort`),
  KEY `type_pid` (`type_pid`),
  KEY `type_name` (`type_name`),
  KEY `type_en` (`type_en`),
  KEY `type_mid` (`type_mid`)
) ENGINE=MyISAM AUTO_INCREMENT=1 DEFAULT CHARSET=utf8;

DROP TABLE IF EXISTS `{prefix}website_type`;
CREATE TABLE `{prefix}website_type` (
  `type_id` smallint(6) unsigned NOT NULL AUTO_INCREMENT,
  `type_name` varchar(60) NOT NULL DEFAULT '',
  `type_en` varchar(60) NOT NULL DEFAULT '',
  `type_sort` smallint(6) unsigned NOT NULL DEFAULT '0',
  `type_mid` smallint(6) unsigned NOT NULL DEFAULT '11',
  `type_pid` smallint(6) unsigned NOT NULL DEFAULT '0',
  `type_status` tinyint(1) unsigned NOT NULL DEFAULT '1',
  `type_tpl` varchar(30) NOT NULL DEFAULT '',
  `type_tpl_list` varchar(30) NOT NULL DEFAULT '',
  `type_tpl_detail` varchar(30) NOT NULL DEFAULT '',
  `type_tpl_play` varchar(30) NOT NULL DEFAULT '',
  `type_tpl_down` varchar(30) NOT NULL DEFAULT '',
  `type_key` varchar(255) NOT NULL DEFAULT '',
  `type_des` varchar(255) NOT NULL DEFAULT '',
  `type_title` varchar(255) NOT NULL DEFAULT '',
  `type_union` varchar(255) NOT NULL DEFAULT '',
  `type_extend` text NOT NULL,
  `type_logo` varchar(255) NOT NULL DEFAULT '',
  `type_pic` varchar(1024) NOT NULL DEFAULT '',
  `type_jumpurl` varchar(150) NOT NULL DEFAULT '',
  PRIMARY KEY (`type_id`),
  KEY `type_sort` (`type_sort`),
  KEY `type_pid` (`type_pid`),
  KEY `type_name` (`type_name`),
  KEY `type_en` (`type_en`),
  KEY `type_mid` (`type_mid`)
) ENGINE=MyISAM AUTO_INCREMENT=1 DEFAULT CHARSET=utf8;

DROP TABLE IF EXISTS `{prefix}manga_type`;
CREATE TABLE `{prefix}manga_type` (
  `type_id` smallint(6) unsigned NOT NULL AUTO_INCREMENT,
  `type_name` varchar(60) NOT NULL DEFAULT '',
  `type_en` varchar(60) NOT NULL DEFAULT '',
  `type_sort` smallint(6) unsigned NOT NULL DEFAULT '0',
  `type_mid` smallint(6) unsigned NOT NULL DEFAULT '12',
  `type_pid` smallint(6) unsigned NOT NULL DEFAULT '0',
  `type_status` tinyint(1) unsigned NOT NULL DEFAULT '1',
  `type_tpl` varchar(30) NOT NULL DEFAULT '',
  `type_tpl_list` varchar(30) NOT NULL DEFAULT '',
  `type_tpl_detail` varchar(30) NOT NULL DEFAULT '',
  `type_tpl_play` varchar(30) NOT NULL DEFAULT '',
  `type_tpl_down` varchar(30) NOT NULL DEFAULT '',
  `type_key` varchar(255) NOT NULL DEFAULT '',
  `type_des` varchar(255) NOT NULL DEFAULT '',
  `type_title` varchar(255) NOT NULL DEFAULT '',
  `type_union` varchar(255) NOT NULL DEFAULT '',
  `type_extend` text NOT NULL,
  `type_logo` varchar(255) NOT NULL DEFAULT '',
  `type_pic` varchar(1024) NOT NULL DEFAULT '',
  `type_jumpurl` varchar(150) NOT NULL DEFAULT '',
  PRIMARY KEY (`type_id`),
  KEY `type_sort` (`type_sort`),
  KEY `type_pid` (`type_pid`),
  KEY `type_name` (`type_name`),
  KEY `type_en` (`type_en`),
  KEY `type_mid` (`type_mid`)
) ENGINE=MyISAM AUTO_INCREMENT=1 DEFAULT CHARSET=utf8;

DROP TABLE IF EXISTS `{prefix}drama_type`;
CREATE TABLE `{prefix}drama_type` (
  `type_id` smallint(6) unsigned NOT NULL AUTO_INCREMENT,
  `type_name` varchar(60) NOT NULL DEFAULT '',
  `type_en` varchar(60) NOT NULL DEFAULT '',
  `type_sort` smallint(6) unsigned NOT NULL DEFAULT '0',
  `type_mid` smallint(6) unsigned NOT NULL DEFAULT '13',
  `type_pid` smallint(6) unsigned NOT NULL DEFAULT '0',
  `type_status` tinyint(1) unsigned NOT NULL DEFAULT '1',
  `type_tpl` varchar(30) NOT NULL DEFAULT '',
  `type_tpl_list` varchar(30) NOT NULL DEFAULT '',
  `type_tpl_detail` varchar(30) NOT NULL DEFAULT '',
  `type_tpl_play` varchar(30) NOT NULL DEFAULT '',
  `type_tpl_down` varchar(30) NOT NULL DEFAULT '',
  `type_key` varchar(255) NOT NULL DEFAULT '',
  `type_des` varchar(255) NOT NULL DEFAULT '',
  `type_title` varchar(255) NOT NULL DEFAULT '',
  `type_union` varchar(255) NOT NULL DEFAULT '',
  `type_extend` text NOT NULL,
  `type_logo` varchar(255) NOT NULL DEFAULT '',
  `type_pic` varchar(1024) NOT NULL DEFAULT '',
  `type_jumpurl` varchar(150) NOT NULL DEFAULT '',
  PRIMARY KEY (`type_id`),
  KEY `type_sort` (`type_sort`),
  KEY `type_pid` (`type_pid`),
  KEY `type_name` (`type_name`),
  KEY `type_en` (`type_en`),
  KEY `type_mid` (`type_mid`)
) ENGINE=MyISAM AUTO_INCREMENT=3 DEFAULT CHARSET=utf8;


-- ----------------------------
-- Table structure for mac_ulog
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}ulog`;
CREATE TABLE `{prefix}ulog` (
  `ulog_id` int(10) unsigned NOT NULL AUTO_INCREMENT ,
  `user_id` int(10) unsigned NOT NULL DEFAULT '0' ,
  `ulog_mid` tinyint(1) unsigned NOT NULL DEFAULT '0' ,
  `ulog_type` tinyint(1) unsigned NOT NULL DEFAULT '1' ,
  `ulog_rid` int(10) unsigned NOT NULL DEFAULT '0' ,
  `ulog_sid` tinyint(3) unsigned NOT NULL DEFAULT '0' ,
  `ulog_nid` smallint(6) unsigned NOT NULL DEFAULT '0' ,
  `ulog_points` smallint(6) unsigned NOT NULL DEFAULT '0' ,
  `ulog_point` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '已观看秒数' ,
  `ulog_duration` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '影片总时长(秒)' ,
  `ulog_time` int(10) unsigned NOT NULL DEFAULT '0' ,
  PRIMARY KEY (`ulog_id`),
  KEY `user_id` (`user_id`),
  KEY `ulog_mid` (`ulog_mid`),
  KEY `ulog_type` (`ulog_type`),
  KEY `ulog_rid` (`ulog_rid`),
  KEY `idx_user_mid_type_time` (`user_id`,`ulog_mid`,`ulog_type`,`ulog_time`)
) ENGINE=MyISAM AUTO_INCREMENT=1 DEFAULT CHARSET=utf8 ;

-- ----------------------------
-- Table structure for mac_vod_play_fail
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}vod_play_fail`;
CREATE TABLE `{prefix}vod_play_fail` (
  `fail_id` int(10) unsigned NOT NULL AUTO_INCREMENT,
  `vod_id` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '影片ID',
  `vod_sid` tinyint(3) unsigned NOT NULL DEFAULT '0' COMMENT '线路序号(第几个播放源)',
  `vod_nid` smallint(6) unsigned NOT NULL DEFAULT '0' COMMENT '集数序号(0=整条线路)',
  `play_from` varchar(30) NOT NULL DEFAULT '' COMMENT '播放器标识(dplayer/videojs等)',
  `vod_name` varchar(255) NOT NULL DEFAULT '' COMMENT '影片名称(冗余,便于后台列表显示)',
  `fail_count` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '累计失败次数',
  `switch_count` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '成功切换到下一线路次数',
  `first_fail_time` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '首次失败时间',
  `last_fail_time` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '最近失败时间',
  `last_fail_ip` varchar(45) NOT NULL DEFAULT '' COMMENT '最近失败IP',
  PRIMARY KEY (`fail_id`),
  UNIQUE KEY `uk_vod_sid_nid` (`vod_id`,`vod_sid`,`vod_nid`),
  KEY `fail_count` (`fail_count`),
  KEY `last_fail_time` (`last_fail_time`)
) ENGINE=InnoDB AUTO_INCREMENT=1 DEFAULT CHARSET=utf8mb4 COMMENT='视频线路播放失败统计';

-- ----------------------------
-- Table structure for mac_vod_audit_rule
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}vod_audit_rule`;
CREATE TABLE `{prefix}vod_audit_rule` (
  `rule_id` int(10) unsigned NOT NULL AUTO_INCREMENT,
  `rule_name` varchar(100) NOT NULL DEFAULT '' COMMENT '规则名称',
  `rule_type` varchar(20) NOT NULL DEFAULT 'title_keyword' COMMENT 'title_keyword|pic_empty|pic_invalid',
  `rule_pattern` varchar(500) NOT NULL DEFAULT '' COMMENT '关键词(每行或|分隔)',
  `rule_action` tinyint(1) unsigned NOT NULL DEFAULT '2' COMMENT '0待审 1通过 2驳回',
  `rule_remark` varchar(255) NOT NULL DEFAULT '' COMMENT '命中时写入的审核备注',
  `rule_status` tinyint(1) unsigned NOT NULL DEFAULT '1' COMMENT '0禁用 1启用',
  `rule_sort` int(10) NOT NULL DEFAULT '0',
  `rule_time_add` int(10) unsigned NOT NULL DEFAULT '0',
  `rule_time` int(10) unsigned NOT NULL DEFAULT '0',
  PRIMARY KEY (`rule_id`),
  KEY `rule_status` (`rule_status`),
  KEY `rule_sort` (`rule_sort`)
) ENGINE=InnoDB AUTO_INCREMENT=1 DEFAULT CHARSET=utf8mb4 COMMENT='视频审核自动规则';

-- ----------------------------
-- Table structure for mac_user
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}user`;
CREATE TABLE `{prefix}user` (
  `user_id` int(10) unsigned NOT NULL AUTO_INCREMENT,
  `group_id` varchar(255) NOT NULL DEFAULT '0' COMMENT '会员组ID,多个用逗号分隔',
  `user_name` varchar(30) NOT NULL DEFAULT '' ,
  `user_pwd` varchar(255) NOT NULL DEFAULT '' ,
  `user_nick_name` varchar(30) NOT NULL DEFAULT '' ,
  `user_qq` varchar(16) NOT NULL DEFAULT '' ,
  `user_email` varchar(30) NOT NULL DEFAULT '' ,
  `user_phone` varchar(16) NOT NULL DEFAULT '' ,
  `user_status` tinyint(1) unsigned NOT NULL DEFAULT '0' ,
  `user_portrait` varchar(100) NOT NULL DEFAULT '' ,
  `user_portrait_thumb` varchar(100) NOT NULL DEFAULT '' ,
  `user_gender` varchar(10) NOT NULL DEFAULT '' COMMENT '性别',
  `user_birthday` varchar(20) NOT NULL DEFAULT '' COMMENT '生日',
  `user_openid_qq` varchar(40) NOT NULL DEFAULT '' ,
  `user_openid_weixin` varchar(40) NOT NULL DEFAULT '' ,
  `user_question` varchar(255) NOT NULL DEFAULT '' ,
  `user_answer` varchar(255) NOT NULL DEFAULT '' ,
  `user_points` int(10) unsigned NOT NULL DEFAULT '0' ,
  `user_points_froze` int(10) unsigned NOT NULL DEFAULT '0' ,
  `user_down_quota` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '下载额度',
  `user_reg_time` int(10) unsigned NOT NULL DEFAULT '0' ,
  `user_reg_ip` int(10) unsigned NOT NULL DEFAULT '0' ,
  `user_login_time` int(10) unsigned NOT NULL DEFAULT '0' ,
  `user_login_ip` int(10) unsigned NOT NULL DEFAULT '0' ,
  `user_last_login_time` int(10) unsigned NOT NULL DEFAULT '0' ,
  `user_last_login_ip` int(10) unsigned NOT NULL DEFAULT '0' ,
  `user_login_num` smallint(6) unsigned NOT NULL DEFAULT '0' ,
  `user_extend` smallint(6) unsigned NOT NULL DEFAULT '0',
  `user_random` varchar(32) NOT NULL DEFAULT '' ,
  `user_end_time` int(10) unsigned NOT NULL DEFAULT '0' ,
  `user_pid` int(10) unsigned NOT NULL DEFAULT '0' ,
  `user_pid_2` int(10) unsigned NOT NULL DEFAULT '0' ,
  `user_pid_3` int(10) unsigned NOT NULL DEFAULT '0' ,
  `user_invite_code` varchar(20) NOT NULL DEFAULT '' COMMENT '邀请码',
  `user_invite_count` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '邀请人数',
  `user_invite_reward_time` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '最后一次发放奖励时间',
  `user_invite_reward_level` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '已发放奖励档次(避免重复发放)',
  PRIMARY KEY (`user_id`),
  KEY `user_invite_code` (`user_invite_code`),
  KEY `type_id` (`group_id`) USING BTREE,
  KEY `user_name` (`user_name`),
  KEY `user_reg_time` (`user_reg_time`)
) ENGINE=InnoDB AUTO_INCREMENT=1 DEFAULT CHARSET=utf8 ;

-- ----------------------------
-- Table structure for mac_tv_login_ticket
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}tv_login_ticket`;
CREATE TABLE `{prefix}tv_login_ticket` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `ticket` varchar(64) NOT NULL COMMENT '二维码公开票据',
  `secret_hash` char(64) NOT NULL COMMENT 'sha256(secret)',
  `status` tinyint(3) unsigned NOT NULL DEFAULT '0' COMMENT '0=pending 1=confirmed 2=consumed 3=expired 4=canceled',
  `user_id` int(10) unsigned NOT NULL DEFAULT '0',
  `client_id` varchar(64) NOT NULL DEFAULT '',
  `device_name` varchar(128) NOT NULL DEFAULT '',
  `login_ip` bigint(20) NOT NULL DEFAULT '0',
  `user_agent` varchar(255) NOT NULL DEFAULT '',
  `created_at` int(10) unsigned NOT NULL DEFAULT '0',
  `expires_at` int(10) unsigned NOT NULL DEFAULT '0',
  `scanned_at` int(10) unsigned NOT NULL DEFAULT '0',
  `confirmed_at` int(10) unsigned NOT NULL DEFAULT '0',
  `consumed_at` int(10) unsigned NOT NULL DEFAULT '0',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_ticket` (`ticket`),
  KEY `idx_status_expires` (`status`,`expires_at`),
  KEY `idx_user_created` (`user_id`,`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='TV扫码登录票据';

-- ----------------------------
-- Table structure for mac_user_favorites
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}user_favorites`;
CREATE TABLE `{prefix}user_favorites` (
  `favorite_id` int(10) unsigned NOT NULL AUTO_INCREMENT,
  `user_id` int(10) unsigned NOT NULL DEFAULT '0',
  `vod_id` int(10) unsigned NOT NULL DEFAULT '0',
  `create_time` int(10) unsigned NOT NULL DEFAULT '0',
  PRIMARY KEY (`favorite_id`),
  UNIQUE KEY `uk_user_vod` (`user_id`, `vod_id`),
  KEY `vod_id` (`vod_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8 COMMENT='APP收藏表';

-- ----------------------------
-- Table structure for mac_user_digg
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}user_digg`;
CREATE TABLE `{prefix}user_digg` (
  `digg_id` int(10) unsigned NOT NULL AUTO_INCREMENT,
  `vod_id` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '目标ID(视频/评论ID)',
  `user_id` int(10) unsigned NOT NULL DEFAULT '0',
  `digg_type` tinyint(1) unsigned NOT NULL DEFAULT '1' COMMENT '1=视频点赞 2=评论点赞 3=评分 4=评论点赞(legacy) 5=评论举报',
  `score` tinyint(3) unsigned NOT NULL DEFAULT '0' COMMENT '评分分值(1-10)，仅 digg_type=3 使用',
  `create_time` int(10) unsigned NOT NULL DEFAULT '0',
  PRIMARY KEY (`digg_id`),
  UNIQUE KEY `uk_target_user_type` (`vod_id`, `user_id`, `digg_type`),
  KEY `user_id` (`user_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8 COMMENT='APP点赞/评分去重表';

-- ----------------------------
-- Table structure for mac_user_access_log
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}user_access_log`;
CREATE TABLE `{prefix}user_access_log` (
  `log_id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `user_id` int(10) unsigned NOT NULL DEFAULT '0',
  `user_name` varchar(60) NOT NULL DEFAULT '',
  `log_action` varchar(60) NOT NULL DEFAULT '',
  `log_mid` tinyint(1) unsigned NOT NULL DEFAULT '0',
  `log_rid` int(10) unsigned NOT NULL DEFAULT '0',
  `log_ip` bigint(20) unsigned NOT NULL DEFAULT '0',
  `log_device` varchar(100) NOT NULL DEFAULT '',
  `log_os` varchar(60) NOT NULL DEFAULT '',
  `log_browser` varchar(100) NOT NULL DEFAULT '',
  `log_path` varchar(255) NOT NULL DEFAULT '',
  `log_anonymized` tinyint(1) unsigned NOT NULL DEFAULT '0',
  `log_time` int(10) unsigned NOT NULL DEFAULT '0',
  PRIMARY KEY (`log_id`),
  KEY `user_id` (`user_id`),
  KEY `log_action` (`log_action`),
  KEY `log_time` (`log_time`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8 COMMENT='用户访问日志表';

-- ----------------------------
-- Table structure for mac_visit
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}visit`;
CREATE TABLE `{prefix}visit` (
  `visit_id` int(10) unsigned NOT NULL AUTO_INCREMENT ,
  `user_id` int(10) unsigned DEFAULT '0',
  `visit_ip` int(10) unsigned NOT NULL DEFAULT '0' ,
  `visit_ly` varchar(100) NOT NULL DEFAULT '',
  `visit_time` int(10) unsigned NOT NULL DEFAULT '0' ,
  PRIMARY KEY (`visit_id`),
  KEY `user_id` (`user_id`),
  KEY `visit_time` (`visit_time`)
) ENGINE=MyISAM AUTO_INCREMENT=1 DEFAULT CHARSET=utf8 ;

-- ----------------------------
-- Table structure for mac_vod
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}vod`;
CREATE TABLE `{prefix}vod` (
  `vod_id` int(10) unsigned NOT NULL AUTO_INCREMENT ,
  `type_id` smallint(6) NOT NULL DEFAULT '0' ,
  `type_id_1` smallint(6) unsigned NOT NULL DEFAULT '0' ,
  `group_id` smallint(6) unsigned NOT NULL DEFAULT '0' ,
  `vod_name` varchar(255) NOT NULL DEFAULT '' ,
  `vod_sub` varchar(255) NOT NULL DEFAULT '' ,
  `vod_en` varchar(255) NOT NULL DEFAULT '' ,
  `vod_status` tinyint(1) unsigned NOT NULL DEFAULT '0' COMMENT '0待审 1已审 2驳回 3草稿 4定时',
  `vod_audit_remark` varchar(255) NOT NULL DEFAULT '' COMMENT '审核备注(驳回理由)',
  `vod_letter` char(1) NOT NULL DEFAULT '' ,
  `vod_color` varchar(6) NOT NULL DEFAULT '' ,
  `vod_tag` varchar(255) NOT NULL DEFAULT '' ,
  `vod_class` varchar(255) NOT NULL DEFAULT '' ,
  `vod_pic` varchar(1024) NOT NULL DEFAULT '' ,
  `vod_pic_thumb` varchar(1024) NOT NULL DEFAULT '' ,
  `vod_pic_slide` varchar(1024) NOT NULL DEFAULT '' ,
  `vod_pic_original` varchar(1024) NOT NULL DEFAULT '' ,
  `vod_pic_screenshot` text,
  `vod_actor` varchar(255) NOT NULL DEFAULT '' ,
  `vod_director` varchar(255) NOT NULL DEFAULT '' ,
  `vod_writer` varchar(100) NOT NULL DEFAULT '' ,
  `vod_behind` varchar(100) NOT NULL DEFAULT '' ,
  `vod_blurb` varchar(255) NOT NULL DEFAULT '' ,
  `vod_remarks` varchar(100) NOT NULL DEFAULT '' ,
  `vod_pubdate` varchar(100) NOT NULL DEFAULT '' ,
  `vod_publish_time` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '定时上架时间戳',
  `vod_total` mediumint(8) unsigned NOT NULL DEFAULT '0' ,
  `vod_serial` varchar(20) NOT NULL DEFAULT '0' ,
  `vod_tv` varchar(30) NOT NULL DEFAULT '' ,
  `vod_weekday` varchar(30) NOT NULL DEFAULT '' ,
  `vod_area` varchar(20) NOT NULL DEFAULT '' ,
  `vod_lang` varchar(10) NOT NULL DEFAULT '' ,
  `vod_year` varchar(10) NOT NULL DEFAULT '' ,
  `vod_version` varchar(30) NOT NULL DEFAULT '' ,
  `vod_state` varchar(30) NOT NULL DEFAULT '' ,
  `vod_author` varchar(60) NOT NULL DEFAULT '' ,
  `vod_jumpurl` varchar(150) NOT NULL DEFAULT '' ,
  `vod_tpl` varchar(30) NOT NULL DEFAULT '' ,
  `vod_tpl_play` varchar(30) NOT NULL DEFAULT '' ,
  `vod_tpl_down` varchar(30) NOT NULL DEFAULT '' ,
  `vod_isend` tinyint(1) unsigned NOT NULL DEFAULT '0' ,
  `vod_lock` tinyint(1) unsigned NOT NULL DEFAULT '0' ,
  `vod_level` tinyint(1) unsigned NOT NULL DEFAULT '0' ,
  `vod_copyright` tinyint(1) unsigned NOT NULL DEFAULT '0' ,
  `vod_points` smallint(6) unsigned NOT NULL DEFAULT '0' ,
  `vod_points_play` smallint(6) unsigned NOT NULL DEFAULT '0' ,
  `vod_points_down` smallint(6) unsigned NOT NULL DEFAULT '0' ,
  `vod_hits` mediumint(8) unsigned NOT NULL DEFAULT '0' ,
  `vod_hits_day` mediumint(8) unsigned NOT NULL DEFAULT '0' ,
  `vod_hits_week` mediumint(8) unsigned NOT NULL DEFAULT '0' ,
  `vod_hits_month` mediumint(8) unsigned NOT NULL DEFAULT '0' ,
  `vod_duration` varchar(10) NOT NULL DEFAULT '' ,
  `vod_up` mediumint(8) unsigned NOT NULL DEFAULT '0' ,
  `vod_down` mediumint(8) unsigned NOT NULL DEFAULT '0' ,
  `vod_score` decimal(3,1) unsigned NOT NULL DEFAULT '0.0' ,
  `vod_score_all` mediumint(8) unsigned NOT NULL DEFAULT '0' ,
  `vod_score_num` mediumint(8) unsigned NOT NULL DEFAULT '0' ,
  `vod_time` int(10) unsigned NOT NULL DEFAULT '0' ,
  `vod_time_add` int(10) unsigned NOT NULL DEFAULT '0' ,
  `vod_time_update` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '采集更新时间',
  `vod_stint_play` tinyint(1) unsigned NOT NULL DEFAULT '0' COMMENT '播放限制',
  `vod_stint_down` tinyint(1) unsigned NOT NULL DEFAULT '0' COMMENT '下载限制',
  `vod_time_hits` int(10) unsigned NOT NULL DEFAULT '0' ,
  `vod_time_make` int(10) unsigned NOT NULL DEFAULT '0' ,
  `vod_recycle_time` int(10) unsigned NOT NULL DEFAULT '0' ,
  `vod_trysee` smallint(6) unsigned NOT NULL DEFAULT '0' ,
  `vod_douban_id` int(10) unsigned NOT NULL DEFAULT '0' ,
  `vod_douban_score` decimal(3,1) unsigned NOT NULL DEFAULT '0.0' ,
  `vod_reurl` varchar(255) NOT NULL DEFAULT '' ,
  `vod_rel_vod` varchar(255) NOT NULL DEFAULT '' ,
  `vod_rel_art` varchar(255) NOT NULL DEFAULT '' ,
  `vod_pwd` varchar(10) NOT NULL DEFAULT '' ,
  `vod_pwd_url` varchar(255) NOT NULL DEFAULT '' ,
  `vod_pwd_play` varchar(10) NOT NULL DEFAULT '' ,
  `vod_pwd_play_url` varchar(255) NOT NULL DEFAULT '' ,
  `vod_pwd_down` varchar(10) NOT NULL DEFAULT '' ,
  `vod_pwd_down_url` varchar(255) NOT NULL DEFAULT '' ,
  `vod_content` mediumtext,
  `vod_play_from` mediumtext,
  `vod_play_server` mediumtext,
  `vod_play_note` mediumtext,
  `vod_play_url` mediumtext,
  `vod_down_from` mediumtext,
  `vod_down_server` mediumtext,
  `vod_down_note` mediumtext,
  `vod_down_url` mediumtext,
  `vod_plot` tinyint(1) unsigned NOT NULL DEFAULT '0' ,
  `vod_plot_name` mediumtext,
  `vod_plot_detail` mediumtext,
  `vod_share_count` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '分享次数',
  PRIMARY KEY (`vod_id`),
  KEY `type_id` (`type_id`) USING BTREE,
  KEY `type_id_1` (`type_id_1`) USING BTREE,
  KEY `vod_level` (`vod_level`) USING BTREE,
  KEY `vod_hits` (`vod_hits`) USING BTREE,
  KEY `vod_letter` (`vod_letter`) USING BTREE,
  KEY `vod_name` (`vod_name`(100)) USING BTREE,
  KEY `vod_year` (`vod_year`) USING BTREE,
  KEY `vod_area` (`vod_area`) USING BTREE,
  KEY `vod_lang` (`vod_lang`) USING BTREE,
  KEY `vod_tag` (`vod_tag`(100)) USING BTREE,
  KEY `vod_class` (`vod_class`(100)) USING BTREE,
  KEY `vod_lock` (`vod_lock`) USING BTREE,
  KEY `vod_up` (`vod_up`) USING BTREE,
  KEY `vod_down` (`vod_down`) USING BTREE,
  KEY `vod_en` (`vod_en`(100)) USING BTREE,
  KEY `vod_hits_day` (`vod_hits_day`) USING BTREE,
  KEY `vod_hits_week` (`vod_hits_week`) USING BTREE,
  KEY `vod_hits_month` (`vod_hits_month`) USING BTREE,
  KEY `vod_plot` (`vod_plot`) USING BTREE,
  KEY `vod_points_play` (`vod_points_play`) USING BTREE,
  KEY `vod_points_down` (`vod_points_down`) USING BTREE,
  KEY `group_id` (`group_id`) USING BTREE,
  KEY `vod_time_add` (`vod_time_add`) USING BTREE,
  KEY `vod_time` (`vod_time`) USING BTREE,
  KEY `vod_publish_time` (`vod_publish_time`) USING BTREE,
  KEY `vod_time_make` (`vod_time_make`) USING BTREE,
  KEY `vod_actor` (`vod_actor`(100)) USING BTREE,
  KEY `vod_director` (`vod_director`(100)) USING BTREE,
  KEY `vod_score_all` (`vod_score_all`) USING BTREE,
  KEY `vod_score_num` (`vod_score_num`) USING BTREE,
  KEY `vod_total` (`vod_total`) USING BTREE,
  KEY `vod_score` (`vod_score`) USING BTREE,
  KEY `vod_version` (`vod_version`),
  KEY `vod_state` (`vod_state`),
  KEY `vod_isend` (`vod_isend`)
) ENGINE=MyISAM AUTO_INCREMENT=1 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci ;

-- ----------------------------
-- Table structure for mac_website
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}website`;
CREATE TABLE `{prefix}website` (
  `website_id` int(10) unsigned NOT NULL AUTO_INCREMENT,
  `type_id` smallint(5) unsigned NOT NULL DEFAULT '0',
  `type_id_1` smallint(5) unsigned NOT NULL DEFAULT '0',
  `website_name` varchar(60) NOT NULL DEFAULT '',
  `website_sub` varchar(255) NOT NULL DEFAULT '',
  `website_en` varchar(255) NOT NULL DEFAULT '',
  `website_status` tinyint(1) unsigned NOT NULL DEFAULT '0',
  `website_letter` char(1) NOT NULL DEFAULT '',
  `website_color` varchar(6) NOT NULL DEFAULT '',
  `website_lock` tinyint(1) unsigned NOT NULL DEFAULT '0',
  `website_sort` int(10) NOT NULL DEFAULT '0',
  `website_jumpurl` varchar(255) NOT NULL DEFAULT '',
  `website_pic` varchar(1024) NOT NULL DEFAULT '',
  `website_pic_screenshot` text,
  `website_logo` varchar(255) NOT NULL DEFAULT '',
  `website_area` varchar(20) NOT NULL DEFAULT '',
  `website_lang` varchar(10) NOT NULL DEFAULT '',
  `website_level` tinyint(1) unsigned NOT NULL DEFAULT '0',
  `website_time` int(10) unsigned NOT NULL DEFAULT '0',
  `website_time_add` int(10) unsigned NOT NULL DEFAULT '0',
  `website_time_hits` int(10) unsigned NOT NULL DEFAULT '0',
  `website_time_make` int(10) unsigned NOT NULL DEFAULT '0',
  `website_time_referer` int(10) unsigned NOT NULL DEFAULT '0',
  `website_hits` mediumint(8) unsigned NOT NULL DEFAULT '0',
  `website_hits_day` mediumint(8) unsigned NOT NULL DEFAULT '0',
  `website_hits_week` mediumint(8) unsigned NOT NULL DEFAULT '0',
  `website_hits_month` mediumint(8) unsigned NOT NULL DEFAULT '0',
  `website_score` decimal(3,1) unsigned NOT NULL DEFAULT '0.0',
  `website_score_all` mediumint(8) unsigned NOT NULL DEFAULT '0',
  `website_score_num` mediumint(8) unsigned NOT NULL DEFAULT '0',
  `website_up` mediumint(8) unsigned NOT NULL DEFAULT '0',
  `website_down` mediumint(8) unsigned NOT NULL DEFAULT '0',
  `website_referer` mediumint(8) unsigned NOT NULL DEFAULT '0',
  `website_referer_day` mediumint(8) unsigned NOT NULL DEFAULT '0',
  `website_referer_week` mediumint(8) unsigned NOT NULL DEFAULT '0',
  `website_referer_month` mediumint(8) unsigned NOT NULL DEFAULT '0',
  `website_tag` varchar(100) NOT NULL DEFAULT '',
  `website_class` varchar(255) NOT NULL DEFAULT '',
  `website_remarks` varchar(100) NOT NULL DEFAULT '',
  `website_tpl` varchar(30) NOT NULL DEFAULT '',
  `website_blurb` varchar(255) NOT NULL DEFAULT '',
  `website_content` mediumtext NOT NULL,
  PRIMARY KEY (`website_id`),
  KEY `type_id` (`type_id`),
  KEY `type_id_1` (`type_id_1`),
  KEY `website_name` (`website_name`),
  KEY `website_en` (`website_en`),
  KEY `website_letter` (`website_letter`),
  KEY `website_sort` (`website_sort`),
  KEY `website_lock` (`website_lock`),
  KEY `website_time` (`website_time`),
  KEY `website_time_add` (`website_time_add`),
  KEY `website_time_referer` (`website_time_referer`),
  KEY `website_hits` (`website_hits`),
  KEY `website_hits_day` (`website_hits_day`),
  KEY `website_hits_week` (`website_hits_week`),
  KEY `website_hits_month` (`website_hits_month`),
  KEY `website_time_make` (`website_time_make`),
  KEY `website_score` (`website_score`),
  KEY `website_score_all` (`website_score_all`),
  KEY `website_score_num` (`website_score_num`),
  KEY `website_up` (`website_up`),
  KEY `website_down` (`website_down`),
  KEY `website_level` (`website_level`),
  KEY `website_tag` (`website_tag`),
  KEY `website_class` (`website_class`),
  KEY `website_referer` (`website_referer`),
  KEY `website_referer_day` (`website_referer_day`),
  KEY `website_referer_week` (`website_referer_week`),
  KEY `website_referer_month` (`website_referer_month`)
) ENGINE=MyISAM AUTO_INCREMENT=1 DEFAULT CHARSET=utf8 ;


-- ----------------------------
-- Table structure for mac_vod_search
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}vod_search`;
CREATE TABLE `{prefix}vod_search` (
  `search_key` char(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL COMMENT '搜索键（关键词md5）',
  `search_word` varchar(128) CHARACTER SET utf8mb4 COLLATE utf8mb4_general_ci NOT NULL COMMENT '搜索关键词',
  `search_field` varchar(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL COMMENT '搜索字段名（可有多个，用|分隔）',
  `search_hit_count` bigint unsigned NOT NULL DEFAULT '0' COMMENT '搜索命中次数',
  `search_last_hit_time` int unsigned NOT NULL DEFAULT '0' COMMENT '最近命中时间',
  `search_update_time` int unsigned NOT NULL DEFAULT '0' COMMENT '添加时间',
  `search_result_count` int unsigned NOT NULL DEFAULT '0' COMMENT '结果Id数量',
  `search_result_ids` mediumtext CHARACTER SET ascii COLLATE ascii_bin NOT NULL COMMENT '搜索结果Id列表，英文半角逗号分隔',
  PRIMARY KEY (`search_key`),
  KEY `search_field` (`search_field`),
  KEY `search_update_time` (`search_update_time`),
  KEY `search_hit_count` (`search_hit_count`),
  KEY `search_last_hit_time` (`search_last_hit_time`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci COMMENT='vod搜索缓存表';


-- ----------------------------
-- Table structure for mac_search_query_log
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}search_query_log`;
CREATE TABLE `{prefix}search_query_log` (
  `log_id` int(10) unsigned NOT NULL AUTO_INCREMENT,
  `user_id` int(10) unsigned NOT NULL DEFAULT '0',
  `mid` tinyint(3) unsigned NOT NULL DEFAULT '1',
  `keyword` varchar(128) CHARACTER SET utf8mb4 COLLATE utf8mb4_general_ci NOT NULL DEFAULT '',
  `log_time` int(10) unsigned NOT NULL DEFAULT '0',
  PRIMARY KEY (`log_id`),
  KEY `idx_user_time` (`user_id`,`log_time`),
  KEY `idx_time` (`log_time`),
  KEY `idx_keyword` (`keyword`(32))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci COMMENT='前台搜索关键词日志（热门词/用户历史）';


-- ----------------------------
-- Table structure for mac_seo_ai_result
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}seo_ai_result`;
CREATE TABLE `{prefix}seo_ai_result` (
  `seo_id` int(10) unsigned NOT NULL AUTO_INCREMENT,
  `seo_mid` tinyint(3) unsigned NOT NULL DEFAULT '0',
  `seo_obj_id` int(10) unsigned NOT NULL DEFAULT '0',
  `seo_obj_uuid` char(36) NOT NULL DEFAULT '',
  `seo_title` varchar(255) NOT NULL DEFAULT '',
  `seo_keywords` varchar(500) NOT NULL DEFAULT '',
  `seo_description` varchar(500) NOT NULL DEFAULT '',
  `seo_provider` varchar(32) NOT NULL DEFAULT '',
  `seo_model` varchar(64) NOT NULL DEFAULT '',
  `seo_source_hash` char(40) NOT NULL DEFAULT '',
  `seo_error` varchar(255) NOT NULL DEFAULT '',
  `seo_status` tinyint(3) unsigned NOT NULL DEFAULT '1',
  `seo_time_add` int(10) unsigned NOT NULL DEFAULT '0',
  `seo_time_update` int(10) unsigned NOT NULL DEFAULT '0',
  PRIMARY KEY (`seo_id`),
  UNIQUE KEY `seo_obj` (`seo_mid`,`seo_obj_id`),
  UNIQUE KEY `seo_obj_uuid` (`seo_mid`,`seo_obj_uuid`),
  KEY `seo_time_update` (`seo_time_update`)
) ENGINE=MyISAM AUTO_INCREMENT=1 DEFAULT CHARSET=utf8;

-- -----------------------------------------------------------------------------
-- Table structure for mac_analytics_day_overview
-- -----------------------------------------------------------------------------
DROP TABLE IF EXISTS `{prefix}analytics_day_overview`;
CREATE TABLE `{prefix}analytics_day_overview` (
  `stat_date` date NOT NULL COMMENT '统计日（站点时区日历日）',
  `pv` bigint(20) unsigned NOT NULL DEFAULT '0' COMMENT '页面浏览量',
  `uv` bigint(20) unsigned NOT NULL DEFAULT '0' COMMENT '独立访客（按 visitor_id/cookie 去重，由任务写入）',
  `session_cnt` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '会话数',
  `new_reg` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '新注册用户数',
  `user_login_dau` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '登录日活（当日有登录行为的用户数）',
  `user_active_mau` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '月活（自然月内去重活跃，可月末回填或滚动窗口）',
  `order_paid_cnt` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '已支付订单笔数',
  `order_paid_amount` decimal(14,2) unsigned NOT NULL DEFAULT '0.00' COMMENT '已支付订单金额',
  `recharge_amount` decimal(14,2) unsigned NOT NULL DEFAULT '0.00' COMMENT '充值类金额（可与订单拆分或等于 order 中充值类型汇总）',
  `ad_impression` bigint(20) unsigned NOT NULL DEFAULT '0' COMMENT '广告曝光',
  `ad_click` bigint(20) unsigned NOT NULL DEFAULT '0' COMMENT '广告点击',
  `avg_session_duration_sec` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '平均会话时长（秒）',
  `bounce_rate` decimal(6,2) NOT NULL DEFAULT '0.00' COMMENT '跳出率 0-100（单页会话/总会话）',
  `retention_d1` decimal(6,2) NOT NULL DEFAULT '0.00' COMMENT '次日留存率 0-100（按 cohort 任务写入）',
  `retention_d7` decimal(6,2) NOT NULL DEFAULT '0.00' COMMENT '7日留存率',
  `retention_d30` decimal(6,2) NOT NULL DEFAULT '0.00' COMMENT '30日留存率',
  `pv_web` bigint(20) unsigned NOT NULL DEFAULT '0' COMMENT 'Web 端 PV',
  `pv_h5` bigint(20) unsigned NOT NULL DEFAULT '0' COMMENT 'H5 端 PV',
  `pv_android` bigint(20) unsigned NOT NULL DEFAULT '0' COMMENT 'Android PV',
  `pv_ios` bigint(20) unsigned NOT NULL DEFAULT '0' COMMENT 'iOS PV',
  `pv_other` bigint(20) unsigned NOT NULL DEFAULT '0' COMMENT '未知/其它端 PV',
  `updated_at` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '本条汇总更新时间 UNIX',
  PRIMARY KEY (`stat_date`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='运营统计-全站按日汇总';


-- -----------------------------------------------------------------------------
-- Table structure for mac_analytics_day_dim
-- -----------------------------------------------------------------------------
DROP TABLE IF EXISTS `{prefix}analytics_day_dim`;
CREATE TABLE `{prefix}analytics_day_dim` (
  `analytics_day_id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `stat_date` date NOT NULL,
  `dim_type` varchar(32) NOT NULL COMMENT '维度类型',
  `dim_key` varchar(128) NOT NULL COMMENT '维度取值',
  `pv` bigint(20) unsigned NOT NULL DEFAULT '0',
  `uv` bigint(20) unsigned NOT NULL DEFAULT '0',
  `session_cnt` int(10) unsigned NOT NULL DEFAULT '0',
  `new_reg` int(10) unsigned NOT NULL DEFAULT '0',
  `dau` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '该切片下日活（定义与任务一致即可）',
  `order_paid_cnt` int(10) unsigned NOT NULL DEFAULT '0',
  `order_paid_amount` decimal(14,2) unsigned NOT NULL DEFAULT '0.00',
  `ad_click` bigint(20) unsigned NOT NULL DEFAULT '0',
  `updated_at` int(10) unsigned NOT NULL DEFAULT '0',
  PRIMARY KEY (`analytics_day_id`),
  UNIQUE KEY `uk_date_dim` (`stat_date`,`dim_type`,`dim_key`),
  KEY `idx_dim_type_date` (`dim_type`,`stat_date`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='运营统计-按日多维切片';


-- -----------------------------------------------------------------------------
-- Table structure for mac_analytics_hour_dim
-- -----------------------------------------------------------------------------
DROP TABLE IF EXISTS `{prefix}analytics_hour_dim`;
CREATE TABLE `{prefix}analytics_hour_dim` (
  `analytics_hour_id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `stat_hour` datetime NOT NULL COMMENT '整点时间，如 2026-04-15 08:00:00',
  `dim_type` varchar(32) NOT NULL DEFAULT 'all' COMMENT '同 day_dim，all 表示全站',
  `dim_key` varchar(128) NOT NULL DEFAULT '',
  `pv` bigint(20) unsigned NOT NULL DEFAULT '0',
  `uv` bigint(20) unsigned NOT NULL DEFAULT '0',
  `session_cnt` int(10) unsigned NOT NULL DEFAULT '0',
  `updated_at` int(10) unsigned NOT NULL DEFAULT '0',
  PRIMARY KEY (`analytics_hour_id`),
  UNIQUE KEY `uk_hour_dim` (`stat_hour`,`dim_type`,`dim_key`),
  KEY `idx_hour` (`stat_hour`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='运营统计-按小时多维';


-- -----------------------------------------------------------------------------
-- Table structure for mac_analytics_session
-- -----------------------------------------------------------------------------
DROP TABLE IF EXISTS `{prefix}analytics_session`;
CREATE TABLE `{prefix}analytics_session` (
  `session_id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `session_key` varchar(64) NOT NULL COMMENT '服务端生成或客户端上报的会话ID',
  `visitor_id` varchar(64) NOT NULL DEFAULT '' COMMENT '匿名访客标识（cookie/device）',
  `user_id` int(10) unsigned NOT NULL DEFAULT '0',
  `device_type` varchar(16) NOT NULL DEFAULT '' COMMENT 'web/h5/android/ios',
  `os` varchar(32) NOT NULL DEFAULT '',
  `browser` varchar(32) NOT NULL DEFAULT '',
  `app_version` varchar(32) NOT NULL DEFAULT '',
  `region_code` varchar(16) NOT NULL DEFAULT '' COMMENT '省/国家等简码',
  `channel` varchar(64) NOT NULL DEFAULT '' COMMENT '渠道：utm、应用市场等',
  `entry_path` varchar(512) NOT NULL DEFAULT '' COMMENT '落地路径',
  `exit_path` varchar(512) NOT NULL DEFAULT '' COMMENT '离开前最后路径',
  `page_count` smallint(5) unsigned NOT NULL DEFAULT '0',
  `duration_sec` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '会话时长',
  `is_bounce` tinyint(1) unsigned NOT NULL DEFAULT '0' COMMENT '是否跳出会话(仅1次浏览即离开)',
  `started_at` int(10) unsigned NOT NULL DEFAULT '0',
  `ended_at` int(10) unsigned NOT NULL DEFAULT '0',
  PRIMARY KEY (`session_id`),
  UNIQUE KEY `uk_session_key` (`session_key`),
  KEY `idx_started` (`started_at`),
  KEY `idx_user` (`user_id`),
  KEY `idx_visitor` (`visitor_id`),
  KEY `idx_device_date` (`device_type`,`started_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='运营统计-会话';


-- -----------------------------------------------------------------------------
-- Table structure for mac_analytics_pageview
-- -----------------------------------------------------------------------------
DROP TABLE IF EXISTS `{prefix}analytics_pageview`;
CREATE TABLE `{prefix}analytics_pageview` (
  `analytics_pageview_id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `session_id` bigint(20) unsigned NOT NULL DEFAULT '0',
  `visitor_id` varchar(64) NOT NULL DEFAULT '',
  `user_id` int(10) unsigned NOT NULL DEFAULT '0',
  `path` varchar(512) NOT NULL DEFAULT '' COMMENT '路径或路由',
  `mid` tinyint(3) unsigned NOT NULL DEFAULT '0' COMMENT '模块 1视频2小说8漫画等，0非内容页',
  `rid` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '内容ID',
  `type_id` smallint(6) unsigned NOT NULL DEFAULT '0' COMMENT '分类ID，便于关联多维',
  `stay_ms` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '停留毫秒（离开页或心跳上报）',
  `prev_path` varchar(512) NOT NULL DEFAULT '' COMMENT '上一页路径，构路径漏斗',
  `referer_host` varchar(255) NOT NULL DEFAULT '',
  `ts` int(10) unsigned NOT NULL DEFAULT '0',
  `stat_date` date NOT NULL,
  PRIMARY KEY (`analytics_pageview_id`),
  KEY `idx_session_ts` (`session_id`,`ts`),
  KEY `idx_ts` (`ts`),
  KEY `idx_stat_date` (`stat_date`),
  KEY `idx_content` (`mid`,`rid`,`ts`),
  KEY `idx_type_ts` (`type_id`,`ts`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='运营统计-页面浏览明细';


-- -----------------------------------------------------------------------------
-- Table structure for mac_analytics_event
-- -----------------------------------------------------------------------------
DROP TABLE IF EXISTS `{prefix}analytics_event`;
CREATE TABLE `{prefix}analytics_event` (
  `analytics_event_id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `event_code` varchar(48) NOT NULL COMMENT '事件编码 ad_click / pay_intent / ...',
  `session_id` bigint(20) unsigned NOT NULL DEFAULT '0',
  `visitor_id` varchar(64) NOT NULL DEFAULT '',
  `user_id` int(10) unsigned NOT NULL DEFAULT '0',
  `device_type` varchar(16) NOT NULL DEFAULT '',
  `region_code` varchar(16) NOT NULL DEFAULT '',
  `mid` tinyint(3) unsigned NOT NULL DEFAULT '0',
  `rid` int(10) unsigned NOT NULL DEFAULT '0',
  `props` varchar(2048) NOT NULL DEFAULT '' COMMENT 'JSON 扩展字段,5.7+ 环境可改为 JSON 类型更优',
  `ts` int(10) unsigned NOT NULL DEFAULT '0',
  `stat_date` date NOT NULL,
  PRIMARY KEY (`analytics_event_id`),
  KEY `idx_event_ts` (`event_code`,`ts`),
  KEY `idx_ts` (`ts`),
  KEY `idx_stat_date` (`stat_date`),
  KEY `idx_session_id` (`session_id`),
  KEY `idx_user_ts` (`user_id`,`ts`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='运营统计-通用事件';


-- -----------------------------------------------------------------------------
-- Table structure for mac_analytics_content_day
-- -----------------------------------------------------------------------------
DROP TABLE IF EXISTS `{prefix}analytics_content_day`;
CREATE TABLE `{prefix}analytics_content_day` (
  `stat_date` date NOT NULL,
  `mid` tinyint(3) unsigned NOT NULL COMMENT '1视频2小说8漫画',
  `content_id` int(10) unsigned NOT NULL,
  `type_id` smallint(6) unsigned NOT NULL DEFAULT '0' COMMENT '分类，冗余便于按类分析',
  `view_pv` bigint(20) unsigned NOT NULL DEFAULT '0',
  `view_uv` bigint(20) unsigned NOT NULL DEFAULT '0',
  `play_or_read_cnt` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '播放/阅读次数（按业务定义）',
  `avg_stay_ms` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '平均停留',
  `bounce_cnt` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '仅访问该内容即离开的会话数（任务算）',
  `collect_add` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '收藏新增',
  `want_add` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '想看新增',
  `order_cnt` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '关联订单数（付费转化）',
  `order_amount` decimal(14,2) unsigned NOT NULL DEFAULT '0.00',
  `updated_at` int(10) unsigned NOT NULL DEFAULT '0',
  PRIMARY KEY (`stat_date`,`mid`,`content_id`),
  KEY `idx_date_type` (`stat_date`,`type_id`),
  KEY `idx_hot` (`stat_date`,`view_pv`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='运营统计-内容按日效果';


-- -----------------------------------------------------------------------------
-- Table structure for mac_analytics_retention_cohort
-- -----------------------------------------------------------------------------
DROP TABLE IF EXISTS `{prefix}analytics_retention_cohort`;
CREATE TABLE `{prefix}analytics_retention_cohort` (
  `cohort_date` date NOT NULL COMMENT 'cohort 基准日（常用：注册日）',
  `cohort_type` varchar(16) NOT NULL DEFAULT 'register',
  `return_day` smallint(5) unsigned NOT NULL COMMENT '回访间隔天 0=当日 1=次日',
  `user_cnt` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '该日仍活跃用户数',
  `updated_at` int(10) unsigned NOT NULL DEFAULT '0',
  PRIMARY KEY (`cohort_date`,`cohort_type`,`return_day`),
  KEY `idx_cohort` (`cohort_date`,`cohort_type`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='运营统计-留存 cohort';

-- -----------------------------------------------------------------------------
-- Table structure for mac_content_ai_annotation
-- -----------------------------------------------------------------------------
DROP TABLE IF EXISTS `{prefix}content_ai_annotation`;
CREATE TABLE `{prefix}content_ai_annotation` (
  `id` int(11) unsigned NOT NULL AUTO_INCREMENT,
  `mid` tinyint(1) unsigned NOT NULL DEFAULT '0' COMMENT '模块 1=视频 2=小说',
  `content_id` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '内容 ID',
  `ai_tags` varchar(500) NOT NULL DEFAULT '' COMMENT 'AI 建议标签，逗号分隔',
  `ai_summary` varchar(1000) NOT NULL DEFAULT '' COMMENT 'AI 建议摘要',
  `ai_type_id` smallint(6) unsigned NOT NULL DEFAULT '0' COMMENT 'AI 建议分类，0=无建议',
  `ai_confidence` decimal(4,3) unsigned NOT NULL DEFAULT '0.000' COMMENT '模型自评置信度 0-1',
  `source_hash` char(40) NOT NULL DEFAULT '' COMMENT '源文本 SHA1，用于变更检测',
  `status` tinyint(1) unsigned NOT NULL DEFAULT '0' COMMENT '0=待采纳 1=已采纳 2=已拒绝 3=生成失败',
  `provider` varchar(32) NOT NULL DEFAULT '',
  `model` varchar(64) NOT NULL DEFAULT '',
  `error_msg` varchar(255) NOT NULL DEFAULT '',
  `time_add` int(10) unsigned NOT NULL DEFAULT '0',
  `time_update` int(10) unsigned NOT NULL DEFAULT '0',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_obj` (`mid`,`content_id`),
  KEY `idx_status` (`status`),
  KEY `idx_time_update` (`time_update`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='内容 AI 标注结果（待采纳队列）';

-- -----------------------------------------------------------------------------
-- Table structure for mac_content_quality
-- -----------------------------------------------------------------------------
DROP TABLE IF EXISTS `{prefix}content_quality`;
CREATE TABLE `{prefix}content_quality` (
  `id` int(11) unsigned NOT NULL AUTO_INCREMENT,
  `mid` tinyint(1) unsigned NOT NULL DEFAULT '0' COMMENT '模块 1=视频 2=小说',
  `content_id` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '内容 ID',
  `type_id` smallint(6) unsigned NOT NULL DEFAULT '0' COMMENT '分类，冗余便于按类分析',
  `score_total` decimal(5,2) NOT NULL DEFAULT '0.00' COMMENT '综合质量分',
  `score_behavior` decimal(5,2) NOT NULL DEFAULT '0.00' COMMENT '行为分',
  `score_interact` decimal(5,2) NOT NULL DEFAULT '0.00' COMMENT '互动分',
  `score_complete` decimal(5,2) NOT NULL DEFAULT '0.00' COMMENT '完整度分',
  `score_fresh` decimal(5,2) NOT NULL DEFAULT '0.00' COMMENT '新鲜度分',
  `is_cold_start` tinyint(1) unsigned NOT NULL DEFAULT '0' COMMENT '是否冷启动内容',
  `calc_date` date NOT NULL DEFAULT '1970-01-01' COMMENT '计算日期',
  `time_add` int(10) unsigned NOT NULL DEFAULT '0',
  `time_update` int(10) unsigned NOT NULL DEFAULT '0',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_obj` (`mid`,`content_id`),
  KEY `idx_score` (`mid`,`score_total`),
  KEY `idx_type` (`type_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='内容质量分';

-- -----------------------------------------------------------------------------
-- Table structure for mac_user_profile
-- -----------------------------------------------------------------------------
DROP TABLE IF EXISTS `{prefix}user_profile`;
CREATE TABLE `{prefix}user_profile` (
  `id` int(10) unsigned NOT NULL AUTO_INCREMENT,
  `user_id` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '用户ID',
  `prefer_types` varchar(500) NOT NULL DEFAULT '' COMMENT '偏好分类 JSON [{type_id,w}] Top-N',
  `prefer_tags` varchar(1000) NOT NULL DEFAULT '' COMMENT '偏好标签 JSON Top-N',
  `avg_completion_rate` decimal(5,4) NOT NULL DEFAULT '0.0000' COMMENT '平均完播率 0-1',
  `watch_cnt_window` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '窗口内播放次数',
  `pay_amount_window` decimal(10,2) NOT NULL DEFAULT '0.00' COMMENT '窗口内消费金额',
  `activity_level` tinyint(1) NOT NULL DEFAULT '0' COMMENT '活跃度 0沉睡 1低 2中 3高',
  `last_active_time` int(10) NOT NULL DEFAULT '0' COMMENT '最后活跃时间戳',
  `calc_date` date NOT NULL DEFAULT '1970-01-01' COMMENT '计算日期',
  `time_add` int(10) NOT NULL DEFAULT '0',
  `time_update` int(10) NOT NULL DEFAULT '0',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_user` (`user_id`),
  KEY `idx_activity` (`activity_level`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='用户画像';

-- ----------------------------
-- Table structure for mac_task
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}task`;
CREATE TABLE `{prefix}task` (
  `task_id` int(10) unsigned NOT NULL AUTO_INCREMENT,
  `task_name` varchar(100) NOT NULL DEFAULT '' COMMENT '任务名称',
  `task_type` tinyint(1) unsigned NOT NULL DEFAULT '1' COMMENT '任务类型 1=每日任务 2=新手任务',
  `task_action` varchar(50) NOT NULL DEFAULT '' COMMENT '任务动作标识',
  `task_icon` varchar(255) NOT NULL DEFAULT '' COMMENT '任务图标',
  `task_desc` varchar(255) NOT NULL DEFAULT '' COMMENT '任务描述',
  `task_points` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '奖励积分',
  `task_target` int(10) unsigned NOT NULL DEFAULT '1' COMMENT '目标次数',
  `task_probability` tinyint(3) unsigned NOT NULL DEFAULT '100' COMMENT '任务几率 1-100，领取时获得奖励的概率',
  `task_sort` int(10) NOT NULL DEFAULT '0' COMMENT '排序',
  `task_status` tinyint(1) unsigned NOT NULL DEFAULT '1' COMMENT '状态 0=禁用 1=启用',
  `task_time_add` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '创建时间',
  `task_time` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '更新时间',
  PRIMARY KEY (`task_id`),
  KEY `task_type` (`task_type`),
  UNIQUE KEY `task_action` (`task_action`),
  KEY `task_status` (`task_status`),
  KEY `task_sort` (`task_sort`)
) ENGINE=InnoDB AUTO_INCREMENT=10 DEFAULT CHARSET=utf8mb4 COMMENT='任务定义表';

-- 默认任务（与迁移 migrateSeedDefaultTaskCenterTasks 保持一致）
INSERT INTO `{prefix}task` (`task_id`, `task_name`, `task_type`, `task_action`, `task_icon`, `task_desc`, `task_points`, `task_target`, `task_probability`, `task_sort`, `task_status`, `task_time_add`, `task_time`) VALUES
('1', '每日签到', 1, 'daily_sign', '', '每天签到获得积分奖励', 5, 1, 100, 1, 1, 0, 0),
('2', '观看影片', 1, 'watch_vod', '', '每日观看3部影片', 3, 3, 100, 2, 1, 0, 0),
('3', '分享影片', 1, 'share_vod', '', '每日分享1次影片到社交平台', 2, 1, 100, 3, 1, 0, 0),
('4', '发表评论', 1, 'post_comment', '', '每日发表1条评论', 2, 1, 100, 4, 1, 0, 0),
('5', '绑定手机', 2, 'bind_phone', '', '绑定手机号码', 20, 1, 100, 1, 1, 0, 0),
('6', '绑定邮箱', 2, 'bind_email', '', '绑定电子邮箱', 20, 1, 100, 2, 1, 0, 0),
('7', '设置头像', 2, 'set_portrait', '', '上传个人头像', 10, 1, 100, 3, 1, 0, 0),
('8', '完善资料', 2, 'complete_profile', '', '填写个人昵称等资料', 10, 1, 100, 4, 1, 0, 0),
('9', '首次充值', 2, 'first_pay', '', '完成首次充值', 50, 1, 100, 5, 1, 0, 0);

-- ----------------------------
-- Table structure for mac_task_log
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}task_log`;
CREATE TABLE `{prefix}task_log` (
  `log_id` int(10) unsigned NOT NULL AUTO_INCREMENT,
  `user_id` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '用户ID',
  `task_id` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '任务ID',
  `task_action` varchar(50) NOT NULL DEFAULT '' COMMENT '任务动作标识',
  `log_progress` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '当前进度',
  `log_status` tinyint(1) unsigned NOT NULL DEFAULT '0' COMMENT '状态 0=进行中 1=已完成待领取 2=已领取',
  `log_points` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '获得积分',
  `log_date` date NOT NULL COMMENT '任务日期',
  `log_time` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '记录时间',
  `log_claim_time` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '领取奖励时间',
  PRIMARY KEY (`log_id`),
  UNIQUE KEY `user_task_date` (`user_id`, `task_id`, `log_date`),
  KEY `user_id` (`user_id`),
  KEY `task_id` (`task_id`),
  KEY `log_status` (`log_status`),
  KEY `log_date` (`log_date`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='用户任务记录表';

-- ----------------------------
-- Table structure for mac_sign_log
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}sign_log`;
CREATE TABLE `{prefix}sign_log` (
  `sign_id` int(10) unsigned NOT NULL AUTO_INCREMENT,
  `user_id` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '用户ID',
  `sign_date` date NOT NULL COMMENT '签到日期',
  `sign_time` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '签到时间戳',
  `sign_points` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '获得积分',
  `sign_serial_days` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '连续签到天数',
  PRIMARY KEY (`sign_id`),
  UNIQUE KEY `user_date` (`user_id`, `sign_date`),
  KEY `user_id` (`user_id`),
  KEY `sign_date` (`sign_date`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='签到记录表';

-- ----------------------------
-- Table structure for mac_sign_milestone
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}sign_milestone`;
CREATE TABLE `{prefix}sign_milestone` (
  `milestone_id` int(10) unsigned NOT NULL AUTO_INCREMENT,
  `milestone_name` varchar(100) NOT NULL DEFAULT '' COMMENT '里程碑名称',
  `milestone_days` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '所需连续签到天数',
  `milestone_points` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '奖励积分',
  `milestone_icon` varchar(255) NOT NULL DEFAULT '' COMMENT '里程碑图标',
  `milestone_desc` varchar(255) NOT NULL DEFAULT '' COMMENT '里程碑描述',
  `milestone_sort` int(10) NOT NULL DEFAULT '0' COMMENT '排序',
  `milestone_status` tinyint(1) unsigned NOT NULL DEFAULT '1' COMMENT '状态 0=禁用 1=启用',
  `milestone_time_add` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '创建时间',
  `milestone_time` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '更新时间',
  PRIMARY KEY (`milestone_id`),
  KEY `milestone_days` (`milestone_days`),
  KEY `milestone_status` (`milestone_status`),
  KEY `milestone_sort` (`milestone_sort`)
) ENGINE=InnoDB AUTO_INCREMENT=1 DEFAULT CHARSET=utf8mb4 COMMENT='签到里程碑定义表';

-- 签到里程碑默认不预置，后台创建后才会出现在 APP。

-- ----------------------------
-- Table structure for mac_sign_milestone_log
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}sign_milestone_log`;
CREATE TABLE `{prefix}sign_milestone_log` (
  `log_id` int(10) unsigned NOT NULL AUTO_INCREMENT,
  `user_id` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '用户ID',
  `milestone_id` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '里程碑ID',
  `milestone_days` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '里程碑所需天数',
  `log_points` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '获得积分',
  `log_time` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '领取时间',
  PRIMARY KEY (`log_id`),
  UNIQUE KEY `user_milestone` (`user_id`, `milestone_id`),
  KEY `user_id` (`user_id`),
  KEY `milestone_id` (`milestone_id`)
) ENGINE=InnoDB AUTO_INCREMENT=1 DEFAULT CHARSET=utf8mb4 COMMENT='签到里程碑领取记录表';
-- Table structure for mac_ext_provider
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}ext_provider`;
CREATE TABLE `{prefix}ext_provider` (
  `provider_id` int(10) unsigned NOT NULL AUTO_INCREMENT,
  `provider_code` varchar(32) NOT NULL DEFAULT '',
  `provider_name` varchar(80) NOT NULL DEFAULT '',
  `provider_enabled` tinyint(1) unsigned NOT NULL DEFAULT '1',
  `provider_type` varchar(32) NOT NULL DEFAULT 'api',
  `provider_conf` mediumtext NOT NULL,
  `provider_time_add` int(10) unsigned NOT NULL DEFAULT '0',
  `provider_time_update` int(10) unsigned NOT NULL DEFAULT '0',
  PRIMARY KEY (`provider_id`),
  UNIQUE KEY `provider_code` (`provider_code`),
  KEY `provider_enabled` (`provider_enabled`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='External source provider config';

-- ----------------------------
-- Table structure for mac_ext_source_item
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}ext_source_item`;
CREATE TABLE `{prefix}ext_source_item` (
  `item_id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `provider_code` varchar(32) NOT NULL DEFAULT '',
  `item_key` varchar(128) NOT NULL DEFAULT '',
  `item_mid` tinyint(3) unsigned NOT NULL DEFAULT '0',
  `item_title` varchar(255) NOT NULL DEFAULT '',
  `item_subtitle` varchar(255) NOT NULL DEFAULT '',
  `item_snippet` varchar(500) NOT NULL DEFAULT '',
  `item_url` varchar(500) NOT NULL DEFAULT '',
  `item_cover` varchar(500) NOT NULL DEFAULT '',
  `item_score` decimal(8,4) NOT NULL DEFAULT '0.0000',
  `item_release_date` varchar(20) NOT NULL DEFAULT '',
  `item_payload` mediumtext NOT NULL,
  `item_time_add` int(10) unsigned NOT NULL DEFAULT '0',
  `item_time_update` int(10) unsigned NOT NULL DEFAULT '0',
  PRIMARY KEY (`item_id`),
  UNIQUE KEY `uk_provider_item` (`provider_code`,`item_key`),
  KEY `idx_mid_score` (`item_mid`,`item_score`),
  KEY `idx_title` (`item_title`),
  KEY `idx_time_update` (`item_time_update`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='External source normalized items';

-- ----------------------------
-- Table structure for mac_ext_source_map
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}ext_source_map`;
CREATE TABLE `{prefix}ext_source_map` (
  `map_id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `provider_code` varchar(32) NOT NULL DEFAULT '',
  `item_key` varchar(128) NOT NULL DEFAULT '',
  `cms_mid` tinyint(3) unsigned NOT NULL DEFAULT '0',
  `cms_id` int(10) unsigned NOT NULL DEFAULT '0',
  `map_confidence` decimal(8,4) NOT NULL DEFAULT '0.0000',
  `map_time_add` int(10) unsigned NOT NULL DEFAULT '0',
  `map_time_update` int(10) unsigned NOT NULL DEFAULT '0',
  PRIMARY KEY (`map_id`),
  UNIQUE KEY `uk_map` (`provider_code`,`item_key`,`cms_mid`,`cms_id`),
  KEY `idx_cms_obj` (`cms_mid`,`cms_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='External source to CMS mapping';

-- ----------------------------
-- Table structure for mac_ext_search_cache
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}ext_search_cache`;
CREATE TABLE `{prefix}ext_search_cache` (
  `cache_id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `cache_key` char(40) NOT NULL DEFAULT '',
  `query_word` varchar(255) NOT NULL DEFAULT '',
  `query_mid` tinyint(3) unsigned NOT NULL DEFAULT '0',
  `provider_code` varchar(32) NOT NULL DEFAULT '',
  `result_total` int(10) unsigned NOT NULL DEFAULT '0',
  `result_payload` mediumtext NOT NULL,
  `expire_time` int(10) unsigned NOT NULL DEFAULT '0',
  `cache_time_add` int(10) unsigned NOT NULL DEFAULT '0',
  `cache_time_update` int(10) unsigned NOT NULL DEFAULT '0',
  PRIMARY KEY (`cache_id`),
  UNIQUE KEY `uk_cache_key` (`cache_key`),
  KEY `idx_query` (`query_word`,`query_mid`),
  KEY `idx_expire` (`expire_time`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='External search cache';

-- ----------------------------
-- Table structure for mac_ext_sync_job
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}ext_sync_job`;
CREATE TABLE `{prefix}ext_sync_job` (
  `job_id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `provider_code` varchar(32) NOT NULL DEFAULT '',
  `job_type` varchar(32) NOT NULL DEFAULT 'feed_recent',
  `job_status` tinyint(3) unsigned NOT NULL DEFAULT '1',
  `job_param` varchar(1000) NOT NULL DEFAULT '',
  `job_last_run` int(10) unsigned NOT NULL DEFAULT '0',
  `job_next_run` int(10) unsigned NOT NULL DEFAULT '0',
  `job_interval` int(10) unsigned NOT NULL DEFAULT '3600',
  `job_retry` tinyint(3) unsigned NOT NULL DEFAULT '0',
  `job_time_add` int(10) unsigned NOT NULL DEFAULT '0',
  `job_time_update` int(10) unsigned NOT NULL DEFAULT '0',
  PRIMARY KEY (`job_id`),
  KEY `idx_status_next` (`job_status`,`job_next_run`),
  KEY `idx_provider` (`provider_code`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='External source sync jobs';

-- ----------------------------
-- Table structure for mac_ext_sync_log
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}ext_sync_log`;
CREATE TABLE `{prefix}ext_sync_log` (
  `log_id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `job_id` bigint(20) unsigned NOT NULL DEFAULT '0',
  `provider_code` varchar(32) NOT NULL DEFAULT '',
  `log_status` tinyint(3) unsigned NOT NULL DEFAULT '1',
  `log_msg` varchar(1000) NOT NULL DEFAULT '',
  `log_total` int(10) unsigned NOT NULL DEFAULT '0',
  `log_success` int(10) unsigned NOT NULL DEFAULT '0',
  `log_time_add` int(10) unsigned NOT NULL DEFAULT '0',
  PRIMARY KEY (`log_id`),
  KEY `idx_provider_time` (`provider_code`,`log_time_add`),
  KEY `idx_job` (`job_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='External source sync logs';

-- ----------------------------
-- Table structure for mac_chatroom
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}chatroom`;
CREATE TABLE `{prefix}chatroom` (
  `chat_id` int(10) unsigned NOT NULL AUTO_INCREMENT,
  `vod_id` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '影片ID(聊天室房间)',
  `user_id` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '用户ID',
  `user_name` varchar(30) NOT NULL DEFAULT '' COMMENT '用户昵称',
  `chat_content` varchar(500) NOT NULL DEFAULT '' COMMENT '聊天内容',
  `chat_ip` int(10) unsigned NOT NULL DEFAULT '0' COMMENT 'IP',
  `chat_time` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '发送时间',
  `chat_status` tinyint(1) unsigned NOT NULL DEFAULT '1' COMMENT '状态 0=禁用 1=正常',
  `chat_report` mediumint(8) unsigned NOT NULL DEFAULT '0' COMMENT '举报次数',
  PRIMARY KEY (`chat_id`),
  KEY `vod_id` (`vod_id`),
  KEY `user_id` (`user_id`),
  KEY `chat_time` (`chat_time`),
  KEY `chat_status` (`chat_status`),
  KEY `vod_chat` (`vod_id`, `chat_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='聊天室消息表';

-- ----------------------------
-- Table structure for mac_danmaku
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}danmaku`;
CREATE TABLE `{prefix}danmaku` (
  `danmaku_id` int(10) unsigned NOT NULL AUTO_INCREMENT,
  `vod_id` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '影片ID',
  `vod_sid` tinyint(3) unsigned NOT NULL DEFAULT '0' COMMENT '播放源ID',
  `vod_nid` smallint(6) unsigned NOT NULL DEFAULT '0' COMMENT '集数ID',
  `user_id` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '用户ID',
  `user_name` varchar(30) NOT NULL DEFAULT '' COMMENT '用户昵称',
  `danmaku_time` float unsigned NOT NULL DEFAULT '0' COMMENT '弹幕出现的影片时间点(秒)',
  `danmaku_type` tinyint(1) unsigned NOT NULL DEFAULT '0' COMMENT '弹幕类型 0=滚动 1=顶部 2=底部',
  `danmaku_color` varchar(10) NOT NULL DEFAULT '#FFFFFF' COMMENT '弹幕颜色',
  `danmaku_text` varchar(200) NOT NULL DEFAULT '' COMMENT '弹幕内容',
  `danmaku_ip` int(10) unsigned NOT NULL DEFAULT '0' COMMENT 'IP',
  `danmaku_send_time` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '发送时间戳',
  `danmaku_status` tinyint(1) unsigned NOT NULL DEFAULT '1' COMMENT '状态 0=禁用 1=正常',
  `danmaku_report` mediumint(8) unsigned NOT NULL DEFAULT '0' COMMENT '举报次数',
  PRIMARY KEY (`danmaku_id`),
  KEY `vod_id` (`vod_id`),
  KEY `vod_episode` (`vod_id`, `vod_sid`, `vod_nid`),
  KEY `user_id` (`user_id`),
  KEY `danmaku_send_time` (`danmaku_send_time`),
  KEY `danmaku_status` (`danmaku_status`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='弹幕表';

-- ----------------------------
-- Table structure for mac_live_category
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}live_category`;
CREATE TABLE `{prefix}live_category` (
  `cate_id` int(10) unsigned NOT NULL AUTO_INCREMENT COMMENT '分类ID',
  `cate_name` varchar(100) NOT NULL DEFAULT '' COMMENT '分类名称',
  `cate_en` varchar(100) NOT NULL DEFAULT '' COMMENT '分类英文名',
  `cate_pic` varchar(1024) NOT NULL DEFAULT '' COMMENT '分类图片',
  `cate_sort` smallint(5) unsigned NOT NULL DEFAULT '0' COMMENT '排序',
  `cate_status` tinyint(1) unsigned NOT NULL DEFAULT '1' COMMENT '状态 0禁用 1启用',
  `cate_time_add` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '添加时间',
  `cate_time` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '更新时间',
  PRIMARY KEY (`cate_id`),
  KEY `cate_sort` (`cate_sort`),
  KEY `cate_status` (`cate_status`)
) ENGINE=InnoDB AUTO_INCREMENT=1 DEFAULT CHARSET=utf8mb4 COMMENT='直播分类表';

-- ----------------------------
-- Default data for mac_live_category
-- ----------------------------
INSERT INTO `{prefix}live_category` (`cate_name`,`cate_en`,`cate_sort`,`cate_status`,`cate_time_add`,`cate_time`) VALUES
('央视频道','cctv',0,1,0,0),
('卫视频道','wstv',1,1,0,0),
('地方频道','local',2,1,0,0),
('港澳台','hktw',3,1,0,0);

-- ----------------------------
-- Table structure for mac_live
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}live`;
CREATE TABLE `{prefix}live` (
  `live_id` int(10) unsigned NOT NULL AUTO_INCREMENT COMMENT '直播ID',
  `cate_id` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '分类ID',
  `live_name` varchar(255) NOT NULL DEFAULT '' COMMENT '频道名称',
  `live_sub` varchar(255) NOT NULL DEFAULT '' COMMENT '频道副标题',
  `live_en` varchar(255) NOT NULL DEFAULT '' COMMENT '频道英文名',
  `live_pic` varchar(1024) NOT NULL DEFAULT '' COMMENT '频道图片/LOGO',
  `live_url` text COMMENT '播放地址,多线路用#分隔,格式:清晰度名$地址',
  `live_play_from` varchar(255) NOT NULL DEFAULT 'hls' COMMENT '播放来源/协议 hls/flv/rtmp',
  `live_status` tinyint(1) unsigned NOT NULL DEFAULT '1' COMMENT '状态 0禁用 1启用',
  `live_lock` tinyint(1) unsigned NOT NULL DEFAULT '0' COMMENT '锁定 0否 1是',
  `live_sort` smallint(5) unsigned NOT NULL DEFAULT '0' COMMENT '排序',
  `live_level` tinyint(1) unsigned NOT NULL DEFAULT '0' COMMENT '推荐等级',
  `live_hits` mediumint(8) unsigned NOT NULL DEFAULT '0' COMMENT '总点击',
  `live_hits_day` mediumint(8) unsigned NOT NULL DEFAULT '0' COMMENT '日点击',
  `live_hits_week` mediumint(8) unsigned NOT NULL DEFAULT '0' COMMENT '周点击',
  `live_hits_month` mediumint(8) unsigned NOT NULL DEFAULT '0' COMMENT '月点击',
  `live_time_add` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '添加时间',
  `live_time` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '更新时间',
  `live_time_hits` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '最近点击时间',
  `live_blurb` varchar(255) NOT NULL DEFAULT '' COMMENT '简要描述',
  `live_content` text COMMENT '频道介绍',
  PRIMARY KEY (`live_id`),
  KEY `cate_id` (`cate_id`),
  KEY `live_name` (`live_name`(100)),
  KEY `live_status` (`live_status`),
  KEY `live_sort` (`live_sort`),
  KEY `live_level` (`live_level`),
  KEY `live_hits` (`live_hits`),
  KEY `live_time` (`live_time`)
) ENGINE=InnoDB AUTO_INCREMENT=1 DEFAULT CHARSET=utf8mb4 COMMENT='直播频道表';

-- ----------------------------
-- Default data for mac_live (CCTV 默认信号源,管理员可在后台调整)
-- ----------------------------
INSERT INTO `{prefix}live` (`cate_id`,`live_name`,`live_en`,`live_url`,`live_play_from`,`live_status`,`live_sort`,`live_time_add`,`live_time`,`live_blurb`) VALUES
(1,'CCTV-1 综合','cctv1','HD$https://pili-live-hls.cntv.myqcloud.com/live/cctv1hd.m3u8','hls',1,120,0,0,'CCTV-1 综合频道 中央电视台官方直播'),
(1,'CCTV-2 财经','cctv2','HD$https://pili-live-hls.cntv.myqcloud.com/live/cctv2hd.m3u8','hls',1,119,0,0,'CCTV-2 财经频道 中央电视台官方直播'),
(1,'CCTV-3 综艺','cctv3','HD$https://pili-live-hls.cntv.myqcloud.com/live/cctv3hd.m3u8','hls',1,118,0,0,'CCTV-3 综艺频道 中央电视台官方直播'),
(1,'CCTV-4 中文国际','cctv4','HD$https://pili-live-hls.cntv.myqcloud.com/live/cctv4hd.m3u8','hls',1,117,0,0,'CCTV-4 中文国际频道 中央电视台官方直播'),
(1,'CCTV-5 体育','cctv5','HD$https://pili-live-hls.cntv.myqcloud.com/live/cctv5hd.m3u8','hls',1,116,0,0,'CCTV-5 体育频道 中央电视台官方直播'),
(1,'CCTV-5+ 体育赛事','cctv5p','HD$https://pili-live-hls.cntv.myqcloud.com/live/cctv5phd.m3u8','hls',1,115,0,0,'CCTV-5+ 体育赛事频道 中央电视台官方直播'),
(1,'CCTV-6 电影','cctv6','HD$https://pili-live-hls.cntv.myqcloud.com/live/cctv6hd.m3u8','hls',1,114,0,0,'CCTV-6 电影频道 中央电视台官方直播'),
(1,'CCTV-7 国防军事','cctv7','HD$https://pili-live-hls.cntv.myqcloud.com/live/cctv7hd.m3u8','hls',1,113,0,0,'CCTV-7 国防军事频道 中央电视台官方直播'),
(1,'CCTV-8 电视剧','cctv8','HD$https://pili-live-hls.cntv.myqcloud.com/live/cctv8hd.m3u8','hls',1,112,0,0,'CCTV-8 电视剧频道 中央电视台官方直播'),
(1,'CCTV-9 纪录','cctv9','HD$https://pili-live-hls.cntv.myqcloud.com/live/cctv9hd.m3u8','hls',1,111,0,0,'CCTV-9 纪录频道 中央电视台官方直播'),
(1,'CCTV-10 科教','cctv10','HD$https://pili-live-hls.cntv.myqcloud.com/live/cctv10hd.m3u8','hls',1,110,0,0,'CCTV-10 科教频道 中央电视台官方直播'),
(1,'CCTV-11 戏曲','cctv11','HD$https://pili-live-hls.cntv.myqcloud.com/live/cctv11hd.m3u8','hls',1,109,0,0,'CCTV-11 戏曲频道 中央电视台官方直播'),
(1,'CCTV-12 社会与法','cctv12','HD$https://pili-live-hls.cntv.myqcloud.com/live/cctv12hd.m3u8','hls',1,108,0,0,'CCTV-12 社会与法频道 中央电视台官方直播'),
(1,'CCTV-13 新闻','cctv13','HD$https://pili-live-hls.cntv.myqcloud.com/live/cctv13hd.m3u8','hls',1,107,0,0,'CCTV-13 新闻频道 中央电视台官方直播'),
(1,'CCTV-14 少儿','cctv14','HD$https://pili-live-hls.cntv.myqcloud.com/live/cctv14hd.m3u8','hls',1,106,0,0,'CCTV-14 少儿频道 中央电视台官方直播'),
(1,'CCTV-15 音乐','cctv15','HD$https://pili-live-hls.cntv.myqcloud.com/live/cctv15hd.m3u8','hls',1,105,0,0,'CCTV-15 音乐频道 中央电视台官方直播'),
(1,'CCTV-17 农业农村','cctv17','HD$https://pili-live-hls.cntv.myqcloud.com/live/cctv17hd.m3u8','hls',1,104,0,0,'CCTV-17 农业农村频道 中央电视台官方直播');

-- ----------------------------
-- Table structure for mac_user_follow
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}user_follow`;
CREATE TABLE `{prefix}user_follow` (
  `follow_id` int(10) unsigned NOT NULL AUTO_INCREMENT,
  `user_id` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '关注者(发起关注的用户)',
  `follow_uid` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '被关注者',
  `follow_status` tinyint(1) unsigned NOT NULL DEFAULT '1' COMMENT '状态 0=已取消 1=正常',
  `follow_mutual` tinyint(1) unsigned NOT NULL DEFAULT '0' COMMENT '是否互关 0=否 1=是',
  `follow_time` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '关注时间',
  PRIMARY KEY (`follow_id`),
  UNIQUE KEY `uk_user_follow` (`user_id`,`follow_uid`),
  KEY `follow_uid` (`follow_uid`),
  KEY `follow_status` (`follow_status`),
  KEY `follow_time` (`follow_time`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='用户关注关系表';

-- ----------------------------
-- Table structure for mac_share_log
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}share_log`;
CREATE TABLE `{prefix}share_log` (
  `share_id` int(10) unsigned NOT NULL AUTO_INCREMENT,
  `user_id` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '用户ID',
  `share_mid` tinyint(1) unsigned NOT NULL DEFAULT '1' COMMENT '内容模块 1=vod 2=art 3=topic 8=actor 12=manga',
  `share_rid` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '内容ID',
  `share_platform` varchar(30) NOT NULL DEFAULT '' COMMENT '分享平台(weixin/qq/weibo/douyin/bilibili等)',
  `share_ip` int(10) unsigned NOT NULL DEFAULT '0' COMMENT 'IP',
  `share_day` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '分享日期(Ymd,用于按天去重)',
  `share_time` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '分享时间',
  PRIMARY KEY (`share_id`),
  UNIQUE KEY `uk_user_content_day` (`user_id`,`share_mid`,`share_rid`,`share_day`),
  KEY `share_mid_rid` (`share_mid`,`share_rid`),
  KEY `user_id` (`user_id`),
  KEY `share_time` (`share_time`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='内容分享日志表';

-- ----------------------------
-- Table structure for mac_dynamics
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}dynamics`;
CREATE TABLE `{prefix}dynamics` (
  `dynamics_id` int(10) unsigned NOT NULL AUTO_INCREMENT,
  `user_id` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '行为人(产生动态的用户)',
  `dynamics_type` varchar(20) NOT NULL DEFAULT '' COMMENT '动态类型 fav/comment/reply/follow/share/danmaku/chat',
  `dyn_mid` tinyint(1) unsigned NOT NULL DEFAULT '0' COMMENT '关联内容模块(1=vod 2=art 等,跟随/私信类为0)',
  `dyn_rid` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '关联内容ID',
  `dyn_pid` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '关联父ID(如回复的评论ID)',
  `dyn_text` varchar(500) NOT NULL DEFAULT '' COMMENT '动态摘要文本',
  `dyn_extra` varchar(500) NOT NULL DEFAULT '' COMMENT '扩展JSON',
  `dyn_time` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '动态时间',
  PRIMARY KEY (`dynamics_id`),
  KEY `idx_user_time` (`user_id`,`dyn_time`),
  KEY `dynamics_type` (`dynamics_type`),
  KEY `dyn_mid_rid` (`dyn_mid`,`dyn_rid`),
  KEY `dyn_time` (`dyn_time`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='用户动态事件表';

-- ----------------------------
-- Table structure for mac_user_pm
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}user_pm`;
CREATE TABLE `{prefix}user_pm` (
  `pm_id` int(10) unsigned NOT NULL AUTO_INCREMENT,
  `from_uid` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '发信人',
  `to_uid` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '收信人',
  `pm_content` varchar(500) NOT NULL DEFAULT '' COMMENT '私信内容',
  `pm_ip` int(10) unsigned NOT NULL DEFAULT '0' COMMENT 'IP',
  `pm_time` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '发送时间',
  `pm_read` tinyint(1) unsigned NOT NULL DEFAULT '0' COMMENT '是否已读 0=未读 1=已读',
  `pm_status` tinyint(1) unsigned NOT NULL DEFAULT '1' COMMENT '状态 0=禁用 1=正常',
  PRIMARY KEY (`pm_id`),
  KEY `idx_to_read_time` (`to_uid`,`pm_read`,`pm_time`),
  KEY `from_uid` (`from_uid`),
  KEY `pm_time` (`pm_time`),
  KEY `pm_status` (`pm_status`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='用户私信表';

-- -----------------------------------------------------------------------------
-- -----------------------------------------------------------------------------
-- Tables introduced by the former migrations (all embedded in this file)
-- ----------------------------
-- ----------------------------
-- Table structure for mac_drama (short drama, video-compatible vod_* columns)
-- ----------------------------
DROP TABLE IF EXISTS `{prefix}drama`;
CREATE TABLE `{prefix}drama` (

  `drama_id` int(10) unsigned NOT NULL AUTO_INCREMENT ,
  `type_id` smallint(6) NOT NULL DEFAULT '0' ,
  `type_id_1` smallint(6) unsigned NOT NULL DEFAULT '0' ,
  `group_id` smallint(6) unsigned NOT NULL DEFAULT '0' ,
  `drama_name` varchar(255) NOT NULL DEFAULT '' ,
  `drama_sub` varchar(255) NOT NULL DEFAULT '' ,
  `drama_en` varchar(255) NOT NULL DEFAULT '' ,
  `drama_status` tinyint(1) unsigned NOT NULL DEFAULT '0' COMMENT '0待审 1已审 2驳回 3草稿 4定时',
  `drama_audit_remark` varchar(255) NOT NULL DEFAULT '' COMMENT '审核备注(驳回理由)',
  `drama_letter` char(1) NOT NULL DEFAULT '' ,
  `drama_color` varchar(6) NOT NULL DEFAULT '' ,
  `drama_tag` varchar(100) NOT NULL DEFAULT '' ,
  `drama_class` varchar(255) NOT NULL DEFAULT '' ,
  `drama_pic` varchar(1024) NOT NULL DEFAULT '' ,
  `drama_pic_thumb` varchar(1024) NOT NULL DEFAULT '' ,
  `drama_pic_slide` varchar(1024) NOT NULL DEFAULT '' ,
  `drama_pic_original` varchar(1024) NOT NULL DEFAULT '' ,
  `drama_pic_screenshot` text,
  `drama_actor` varchar(255) NOT NULL DEFAULT '' ,
  `drama_director` varchar(255) NOT NULL DEFAULT '' ,
  `drama_writer` varchar(100) NOT NULL DEFAULT '' ,
  `drama_behind` varchar(100) NOT NULL DEFAULT '' ,
  `drama_blurb` varchar(255) NOT NULL DEFAULT '' ,
  `drama_remarks` varchar(100) NOT NULL DEFAULT '' ,
  `drama_pubdate` varchar(100) NOT NULL DEFAULT '' ,
  `drama_publish_time` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '定时上架时间戳',
  `drama_total` mediumint(8) unsigned NOT NULL DEFAULT '0' ,
  `drama_serial` varchar(20) NOT NULL DEFAULT '0' ,
  `drama_tv` varchar(30) NOT NULL DEFAULT '' ,
  `drama_weekday` varchar(30) NOT NULL DEFAULT '' ,
  `drama_area` varchar(20) NOT NULL DEFAULT '' ,
  `drama_lang` varchar(10) NOT NULL DEFAULT '' ,
  `drama_year` varchar(10) NOT NULL DEFAULT '' ,
  `drama_version` varchar(30) NOT NULL DEFAULT '' ,
  `drama_state` varchar(30) NOT NULL DEFAULT '' ,
  `drama_author` varchar(60) NOT NULL DEFAULT '' ,
  `drama_jumpurl` varchar(150) NOT NULL DEFAULT '' ,
  `drama_tpl` varchar(30) NOT NULL DEFAULT '' ,
  `drama_tpl_play` varchar(30) NOT NULL DEFAULT '' ,
  `drama_tpl_down` varchar(30) NOT NULL DEFAULT '' ,
  `drama_isend` tinyint(1) unsigned NOT NULL DEFAULT '0' ,
  `drama_lock` tinyint(1) unsigned NOT NULL DEFAULT '0' ,
  `drama_level` tinyint(1) unsigned NOT NULL DEFAULT '0' ,
  `drama_copyright` tinyint(1) unsigned NOT NULL DEFAULT '0' ,
  `drama_points` smallint(6) unsigned NOT NULL DEFAULT '0' ,
  `drama_points_play` smallint(6) unsigned NOT NULL DEFAULT '0' ,
  `drama_points_down` smallint(6) unsigned NOT NULL DEFAULT '0' ,
  `drama_hits` mediumint(8) unsigned NOT NULL DEFAULT '0' ,
  `drama_hits_day` mediumint(8) unsigned NOT NULL DEFAULT '0' ,
  `drama_hits_week` mediumint(8) unsigned NOT NULL DEFAULT '0' ,
  `drama_hits_month` mediumint(8) unsigned NOT NULL DEFAULT '0' ,
  `drama_duration` varchar(10) NOT NULL DEFAULT '' ,
  `drama_up` mediumint(8) unsigned NOT NULL DEFAULT '0' ,
  `drama_down` mediumint(8) unsigned NOT NULL DEFAULT '0' ,
  `drama_score` decimal(3,1) unsigned NOT NULL DEFAULT '0.0' ,
  `drama_score_all` mediumint(8) unsigned NOT NULL DEFAULT '0' ,
  `drama_score_num` mediumint(8) unsigned NOT NULL DEFAULT '0' ,
  `drama_time` int(10) unsigned NOT NULL DEFAULT '0' ,
  `drama_time_add` int(10) unsigned NOT NULL DEFAULT '0' ,
  `drama_time_hits` int(10) unsigned NOT NULL DEFAULT '0' ,
  `drama_time_make` int(10) unsigned NOT NULL DEFAULT '0' ,
  `drama_recycle_time` int(10) unsigned NOT NULL DEFAULT '0' ,
  `drama_trysee` smallint(6) unsigned NOT NULL DEFAULT '0' ,
  `drama_douban_id` int(10) unsigned NOT NULL DEFAULT '0' ,
  `drama_douban_score` decimal(3,1) unsigned NOT NULL DEFAULT '0.0' ,
  `drama_reurl` varchar(255) NOT NULL DEFAULT '' ,
  `drama_rel_vod` varchar(255) NOT NULL DEFAULT '' ,
  `drama_rel_art` varchar(255) NOT NULL DEFAULT '' ,
  `drama_pwd` varchar(10) NOT NULL DEFAULT '' ,
  `drama_pwd_url` varchar(255) NOT NULL DEFAULT '' ,
  `drama_pwd_play` varchar(10) NOT NULL DEFAULT '' ,
  `drama_pwd_play_url` varchar(255) NOT NULL DEFAULT '' ,
  `drama_pwd_down` varchar(10) NOT NULL DEFAULT '' ,
  `drama_pwd_down_url` varchar(255) NOT NULL DEFAULT '' ,
  `drama_content` mediumtext NOT NULL ,
  `drama_play_from` varchar(255) NOT NULL DEFAULT '' ,
  `drama_play_server` varchar(255) NOT NULL DEFAULT '' ,
  `drama_play_note` varchar(255) NOT NULL DEFAULT '' ,
  `drama_play_url` mediumtext NOT NULL ,
  `drama_down_from` varchar(255) NOT NULL DEFAULT '' ,
  `drama_down_server` varchar(255) NOT NULL DEFAULT '' ,
  `drama_down_note` varchar(255) NOT NULL DEFAULT '' ,
  `drama_down_url` mediumtext NOT NULL ,
  `drama_plot` tinyint(1) unsigned NOT NULL DEFAULT '0' ,
  `drama_plot_name` mediumtext NOT NULL ,
  `drama_plot_detail` mediumtext NOT NULL ,
  `drama_share_count` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '分享次数',
  `vod_id` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '短剧ID(与drama_id一致)',
  `vod_name` varchar(255) NOT NULL DEFAULT '',
  `vod_sub` varchar(255) NOT NULL DEFAULT '',
  `vod_en` varchar(255) NOT NULL DEFAULT '',
  `vod_status` tinyint(1) unsigned NOT NULL DEFAULT '0' COMMENT '0待审 1已审 2驳回 3草稿 4定时',
  `vod_audit_remark` varchar(255) NOT NULL DEFAULT '' COMMENT '审核备注(驳回理由)',
  `vod_letter` char(1) NOT NULL DEFAULT '',
  `vod_color` varchar(6) NOT NULL DEFAULT '',
  `vod_tag` varchar(255) NOT NULL DEFAULT '',
  `vod_class` varchar(255) NOT NULL DEFAULT '',
  `vod_pic` varchar(1024) NOT NULL DEFAULT '',
  `vod_pic_thumb` varchar(1024) NOT NULL DEFAULT '',
  `vod_pic_slide` varchar(1024) NOT NULL DEFAULT '',
  `vod_pic_original` varchar(1024) NOT NULL DEFAULT '',
  `vod_pic_screenshot` text,
  `vod_actor` varchar(255) NOT NULL DEFAULT '',
  `vod_director` varchar(255) NOT NULL DEFAULT '',
  `vod_writer` varchar(100) NOT NULL DEFAULT '',
  `vod_behind` varchar(100) NOT NULL DEFAULT '',
  `vod_blurb` varchar(255) NOT NULL DEFAULT '',
  `vod_remarks` varchar(100) NOT NULL DEFAULT '',
  `vod_pubdate` varchar(100) NOT NULL DEFAULT '',
  `vod_publish_time` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '定时上架时间戳',
  `vod_total` mediumint(8) unsigned NOT NULL DEFAULT '0',
  `vod_serial` varchar(20) NOT NULL DEFAULT '0',
  `vod_tv` varchar(30) NOT NULL DEFAULT '',
  `vod_weekday` varchar(30) NOT NULL DEFAULT '',
  `vod_area` varchar(20) NOT NULL DEFAULT '',
  `vod_lang` varchar(10) NOT NULL DEFAULT '',
  `vod_year` varchar(10) NOT NULL DEFAULT '',
  `vod_version` varchar(30) NOT NULL DEFAULT '',
  `vod_state` varchar(30) NOT NULL DEFAULT '',
  `vod_author` varchar(60) NOT NULL DEFAULT '',
  `vod_jumpurl` varchar(150) NOT NULL DEFAULT '',
  `vod_tpl` varchar(30) NOT NULL DEFAULT '',
  `vod_tpl_play` varchar(30) NOT NULL DEFAULT '',
  `vod_tpl_down` varchar(30) NOT NULL DEFAULT '',
  `vod_isend` tinyint(1) unsigned NOT NULL DEFAULT '0',
  `vod_lock` tinyint(1) unsigned NOT NULL DEFAULT '0',
  `vod_level` tinyint(1) unsigned NOT NULL DEFAULT '0',
  `vod_copyright` tinyint(1) unsigned NOT NULL DEFAULT '0',
  `vod_points` smallint(6) unsigned NOT NULL DEFAULT '0',
  `vod_points_play` smallint(6) unsigned NOT NULL DEFAULT '0',
  `vod_points_down` smallint(6) unsigned NOT NULL DEFAULT '0',
  `vod_hits` mediumint(8) unsigned NOT NULL DEFAULT '0',
  `vod_hits_day` mediumint(8) unsigned NOT NULL DEFAULT '0',
  `vod_hits_week` mediumint(8) unsigned NOT NULL DEFAULT '0',
  `vod_hits_month` mediumint(8) unsigned NOT NULL DEFAULT '0',
  `vod_duration` varchar(10) NOT NULL DEFAULT '',
  `vod_up` mediumint(8) unsigned NOT NULL DEFAULT '0',
  `vod_down` mediumint(8) unsigned NOT NULL DEFAULT '0',
  `vod_score` decimal(3,1) unsigned NOT NULL DEFAULT '0.0',
  `vod_score_all` mediumint(8) unsigned NOT NULL DEFAULT '0',
  `vod_score_num` mediumint(8) unsigned NOT NULL DEFAULT '0',
  `vod_time` int(10) unsigned NOT NULL DEFAULT '0',
  `vod_time_add` int(10) unsigned NOT NULL DEFAULT '0',
  `vod_time_update` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '采集更新时间',
  `vod_stint_play` tinyint(1) unsigned NOT NULL DEFAULT '0' COMMENT '播放限制',
  `vod_stint_down` tinyint(1) unsigned NOT NULL DEFAULT '0' COMMENT '下载限制',
  `vod_time_hits` int(10) unsigned NOT NULL DEFAULT '0',
  `vod_time_make` int(10) unsigned NOT NULL DEFAULT '0',
  `vod_recycle_time` int(10) unsigned NOT NULL DEFAULT '0',
  `vod_trysee` smallint(6) unsigned NOT NULL DEFAULT '0',
  `vod_douban_id` int(10) unsigned NOT NULL DEFAULT '0',
  `vod_douban_score` decimal(3,1) unsigned NOT NULL DEFAULT '0.0',
  `vod_reurl` varchar(255) NOT NULL DEFAULT '',
  `vod_rel_vod` varchar(255) NOT NULL DEFAULT '',
  `vod_rel_art` varchar(255) NOT NULL DEFAULT '',
  `vod_pwd` varchar(10) NOT NULL DEFAULT '',
  `vod_pwd_url` varchar(255) NOT NULL DEFAULT '',
  `vod_pwd_play` varchar(10) NOT NULL DEFAULT '',
  `vod_pwd_play_url` varchar(255) NOT NULL DEFAULT '',
  `vod_pwd_down` varchar(10) NOT NULL DEFAULT '',
  `vod_pwd_down_url` varchar(255) NOT NULL DEFAULT '',
  `vod_content` mediumtext,
  `vod_play_from` mediumtext,
  `vod_play_server` mediumtext,
  `vod_play_note` mediumtext,
  `vod_play_url` mediumtext,
  `vod_down_from` mediumtext,
  `vod_down_server` mediumtext,
  `vod_down_note` mediumtext,
  `vod_down_url` mediumtext,
  `vod_plot` tinyint(1) unsigned NOT NULL DEFAULT '0',
  `vod_plot_name` mediumtext,
  `vod_plot_detail` mediumtext,
  `vod_share_count` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '分享次数',
  PRIMARY KEY (`drama_id`),
  KEY `type_id` (`type_id`) USING BTREE,
  KEY `type_id_1` (`type_id_1`) USING BTREE,
  KEY `group_id` (`group_id`) USING BTREE,
  KEY `vod_id` (`vod_id`) USING BTREE,
  KEY `vod_name` (`vod_name`) USING BTREE,
  KEY `vod_en` (`vod_en`) USING BTREE,
  KEY `vod_letter` (`vod_letter`) USING BTREE,
  KEY `vod_level` (`vod_level`) USING BTREE,
  KEY `vod_status` (`vod_status`) USING BTREE,
  KEY `vod_lock` (`vod_lock`) USING BTREE,
  KEY `vod_plot` (`vod_plot`) USING BTREE,
  KEY `vod_points` (`vod_points`) USING BTREE,
  KEY `vod_points_play` (`vod_points_play`) USING BTREE,
  KEY `vod_points_down` (`vod_points_down`) USING BTREE,
  KEY `vod_play_from` (`vod_play_from`(100)) USING BTREE,
  KEY `vod_hits` (`vod_hits`) USING BTREE,
  KEY `vod_hits_day` (`vod_hits_day`) USING BTREE,
  KEY `vod_hits_week` (`vod_hits_week`) USING BTREE,
  KEY `vod_hits_month` (`vod_hits_month`) USING BTREE,
  KEY `vod_up` (`vod_up`) USING BTREE,
  KEY `vod_down` (`vod_down`) USING BTREE,
  KEY `vod_year` (`vod_year`) USING BTREE,
  KEY `vod_area` (`vod_area`) USING BTREE,
  KEY `vod_lang` (`vod_lang`) USING BTREE,
  KEY `vod_tag` (`vod_tag`) USING BTREE,
  KEY `vod_class` (`vod_class`) USING BTREE,
  KEY `vod_score` (`vod_score`) USING BTREE,
  KEY `vod_score_all` (`vod_score_all`) USING BTREE,
  KEY `vod_score_num` (`vod_score_num`) USING BTREE,
  KEY `vod_total` (`vod_total`) USING BTREE,
  KEY `vod_version` (`vod_version`),
  KEY `vod_state` (`vod_state`),
  KEY `vod_isend` (`vod_isend`),
  KEY `vod_time` (`vod_time`) USING BTREE,
  KEY `vod_time_add` (`vod_time_add`) USING BTREE,
  KEY `vod_time_make` (`vod_time_make`) USING BTREE,
  KEY `vod_publish_time` (`vod_publish_time`) USING BTREE,
  KEY `vod_actor` (`vod_actor`) USING BTREE,
  KEY `vod_director` (`vod_director`) USING BTREE
) ENGINE=MyISAM AUTO_INCREMENT=1 DEFAULT CHARSET=utf8;
CREATE TABLE `{prefix}idsapp_advert` (
    `id` int(10) unsigned NOT NULL AUTO_INCREMENT,
    `name` varchar(255) NOT NULL DEFAULT '' COMMENT '广告名称',
    `position` tinyint(4) unsigned NOT NULL DEFAULT '1' COMMENT '位置',
    `content` varchar(2048) NOT NULL DEFAULT '' COMMENT '广告内容（图片地址、视频地址）',
    `req_type` tinyint(4) NOT NULL DEFAULT '0' COMMENT '跳转方式',
    `req_content` varchar(2048) NOT NULL DEFAULT '' COMMENT '跳转链接（视频id或地址）',
    `start_time` bigint(20) NOT NULL DEFAULT '0' COMMENT '开始时间',
    `end_time` bigint(20) NOT NULL DEFAULT '0' COMMENT '到期时间',
    `status` tinyint(4) NOT NULL DEFAULT '0' COMMENT '状态(0. 禁用  1.启用)',
    `sort` int(11) NOT NULL DEFAULT '0' COMMENT '顺序',
    `ui_mode` int(10) unsigned NOT NULL DEFAULT '0',
    `platform` varchar(32) NOT NULL DEFAULT '' COMMENT '平台:mobile,pc,tv 逗号分隔;空=全部',
    PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8 COMMENT='轮播广告';
CREATE TABLE `{prefix}idsapp_config` (
    `id` int(10) unsigned NOT NULL AUTO_INCREMENT,
    `name` varchar(255) NOT NULL DEFAULT '' COMMENT '配置名',
    `desc` varchar(255) NOT NULL DEFAULT '' COMMENT '描述',
    `param_name` varchar(255) NOT NULL DEFAULT '' COMMENT '配置参数名',
    `value` varchar(255) NOT NULL DEFAULT '' COMMENT '值',
    PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8 COMMENT='idsapp系统广告配置参数';
CREATE TABLE `{prefix}idsapp_request_update` (
    `id` int(10) unsigned NOT NULL AUTO_INCREMENT,
    `vod_id` int(10) unsigned NOT NULL DEFAULT '0',
    `user_id` int(11) NOT NULL DEFAULT '0',
    `update_time` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '更新时间',
    `times` int(10) unsigned NOT NULL DEFAULT '1' COMMENT '催更次数',
    `content` varchar(500) NOT NULL DEFAULT '' COMMENT '催更内容',
    PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8;
CREATE TABLE `{prefix}idsapp_update` (
    `id` int(10) unsigned NOT NULL AUTO_INCREMENT,
    `version_name` varchar(255) NOT NULL DEFAULT '',
    `version_code` int(10) NOT NULL,
    `download_url` varchar(255) NOT NULL,
    `app_size` double unsigned NOT NULL DEFAULT '0',
    `description` varchar(255) NOT NULL DEFAULT '',
    `is_force` int(10) unsigned NOT NULL DEFAULT '0',
    `create_time` int(10) unsigned NOT NULL DEFAULT '0',
    `browser_download_url` VARCHAR(500) NOT NULL DEFAULT '',
    `update_platform` int(2) NULL DEFAULT 1 COMMENT '0全部1安卓2苹果',
    PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8;
CREATE TABLE `{prefix}idsapp_user` (
    `id` int(10) unsigned NOT NULL AUTO_INCREMENT,
    `status` tinyint(3) unsigned NOT NULL DEFAULT '0',
    `user_name` varchar(50) NOT NULL DEFAULT '',
    `user_avatar` varchar(255) NOT NULL DEFAULT '',
    `password` varchar(255) NOT NULL DEFAULT '',
    `auth_token` varchar(255) NOT NULL DEFAULT '',
    `create_time` int(10) unsigned NOT NULL DEFAULT '0',
    PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8 COMMENT='idsapp用户';
CREATE TABLE `{prefix}idsapp_user_find` (
    `id` int(10) unsigned NOT NULL AUTO_INCREMENT,
    `user_id` int(10) unsigned NOT NULL DEFAULT '0',
    `name` varchar(255) NOT NULL DEFAULT '',
    `remark` varchar(255) NOT NULL DEFAULT '',
    `create_time` int(10) unsigned NOT NULL DEFAULT '0',
    PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8;
CREATE TABLE `{prefix}idsapp_user_suggest` (
    `id` int(10) unsigned NOT NULL AUTO_INCREMENT,
    `user_id` int(10) unsigned NOT NULL DEFAULT '0',
    `content` varchar(255) NOT NULL DEFAULT '',
    `email` varchar(255) NOT NULL DEFAULT '' COMMENT '联系邮箱',
    `ip` varchar(50) NOT NULL DEFAULT '' COMMENT 'IP地址',
    `status` tinyint(1) NOT NULL DEFAULT 0 COMMENT '处理状态',
    `create_time` int(10) unsigned NOT NULL DEFAULT '0',
    PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8;
CREATE TABLE `{prefix}idsapp_vod_collect` (
    `id` int(10) unsigned NOT NULL AUTO_INCREMENT,
    `user_id` int(10) unsigned NOT NULL DEFAULT '0',
    `vod_id` int(10) unsigned NOT NULL DEFAULT '0',
    `create_time` int(10) unsigned NOT NULL DEFAULT '0',
    PRIMARY KEY (`id`),
    UNIQUE KEY `user_id` (`user_id`,`vod_id`) USING BTREE
) ENGINE=InnoDB DEFAULT CHARSET=utf8 COMMENT='idsapp视频收藏';
CREATE TABLE `{prefix}idsapp_vod_comment` (
    `id` int(10) unsigned NOT NULL AUTO_INCREMENT,
    `status` int(10) unsigned NOT NULL DEFAULT '0',
    `user_id` int(10) unsigned NOT NULL DEFAULT '0',
    `vod_id` int(10) unsigned NOT NULL DEFAULT '0',
    `comment` varchar(255) NOT NULL DEFAULT '',
    `create_time` int(10) unsigned NOT NULL DEFAULT '0',
    PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8 COMMENT='idsapp视频评论';
CREATE TABLE `{prefix}idsapp_vod_danmu` (
    `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
    `vod_id` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '影视id',
    `url_position` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '集数索引位置',
    `text` varchar(500) NOT NULL DEFAULT '' COMMENT '弹幕内容',
    `color` varchar(255) NOT NULL DEFAULT '' COMMENT '颜色值#eeeeee',
    `time` bigint(20) unsigned NOT NULL DEFAULT '0' COMMENT '弹幕时间',
    `status` int(10) unsigned NOT NULL COMMENT '状态',
    `create_time` bigint(20) unsigned NOT NULL DEFAULT '0' COMMENT '创建时间',
    `user_id` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '用户id',
    `position` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '弹幕位置：0滚动；1上方；2下方',
    `report_times` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '举报次数',
    `seek_to_time` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '跳转时间',
    PRIMARY KEY (`id`),
    KEY `vod_position_status` (`vod_id`,`url_position`,`status`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='idsapp视频弹幕';
CREATE TABLE `{prefix}idsapp_mac_user_extra` (
    `user_id` int unsigned NOT NULL DEFAULT '0',
    `auth_token` varchar(100) NOT NULL DEFAULT '',
    `avatar_update_time` int unsigned NOT NULL DEFAULT '0',
    `invite_code` varchar(20) NOT NULL DEFAULT '',
    `invite_count` int unsigned NOT NULL DEFAULT '0',
    PRIMARY KEY (`user_id`),
    KEY `auth_token` (`auth_token`),
    KEY `invite_code` (`invite_code`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8;
CREATE TABLE `{prefix}idsapp_user_notice` (
    `id` int(10) unsigned NOT NULL AUTO_INCREMENT,
    `user_id` int(10) unsigned NOT NULL DEFAULT '0',
    `from_id` int(10) unsigned NOT NULL DEFAULT '0',
    `from_type` int(10) unsigned NOT NULL DEFAULT '1' COMMENT '类型：1反馈报错；2求片找片',
    `reply_content` varchar(500) NOT NULL DEFAULT '' COMMENT '回复',
    `is_read` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '已读状态：0未读；1已读',
    `create_time` int(10) unsigned NOT NULL DEFAULT '0',
    `reply_link` varchar(255) NOT NULL DEFAULT '',
    PRIMARY KEY (`id`),
    KEY `user_id` (`user_id`,`is_read`,`from_type`) USING BTREE,
    KEY `from_type` (`user_id`,`from_type`) USING BTREE
) ENGINE=InnoDB DEFAULT CHARSET=utf8 COMMENT='消息';
CREATE TABLE `{prefix}idsapp_watch_reward_ad_logs` (
    `id` int unsigned NOT NULL AUTO_INCREMENT,
    `user_id` int unsigned NOT NULL DEFAULT '0',
    `uuid` varchar(100) NOT NULL DEFAULT '',
    `watch_date` int unsigned NOT NULL DEFAULT '0',
    `create_time` int NOT NULL,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uuid` (`uuid`,`watch_date`) USING BTREE,
    KEY `user_id` (`user_id`,`watch_date`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8;
CREATE TABLE `{prefix}idsapp_vod_third_report` (
    `id` int unsigned NOT NULL AUTO_INCREMENT,
    `report_type` int unsigned NOT NULL DEFAULT '1' COMMENT '举报类型：1弹幕',
    `vod_id` int unsigned NOT NULL DEFAULT '0',
    `url_position` int unsigned NOT NULL DEFAULT '0',
    `report_content` varchar(255) NOT NULL DEFAULT '',
    `create_time` int unsigned NOT NULL DEFAULT '0',
    PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8 COMMENT='三方数据举报';
CREATE TABLE `{prefix}idsapp_invite_logs` (
    `id` int unsigned NOT NULL AUTO_INCREMENT,
    `from_user_id` int unsigned NOT NULL DEFAULT '0',
    `device_id` varchar(100) NOT NULL DEFAULT '',
    `event_type` int unsigned NOT NULL DEFAULT '1',
    `create_time` int unsigned NOT NULL DEFAULT '0',
    PRIMARY KEY (`id`),
    KEY `create_time` (`create_time`),
    KEY `from_user_id` (`from_user_id`),
    KEY `device_id` (`device_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8;
CREATE TABLE `{prefix}idsapp_watch_room` (
    `id` int(10) unsigned NOT NULL AUTO_INCREMENT,
    `room_name` varchar(100) NOT NULL DEFAULT '' COMMENT '房间名称',
    `vod_id` int(10) unsigned NOT NULL DEFAULT 0 COMMENT '视频ID',
    `vod_name` varchar(255) NOT NULL DEFAULT '' COMMENT '视频名称',
    `creator_id` int(10) unsigned NOT NULL DEFAULT 0 COMMENT '创建者用户ID',
    `creator_name` varchar(100) NOT NULL DEFAULT '' COMMENT '创建者昵称',
    `max_users` int NOT NULL DEFAULT 10 COMMENT '最大人数',
    `current_users` int NOT NULL DEFAULT 0 COMMENT '当前在线人数',
    `status` tinyint NOT NULL DEFAULT 1 COMMENT '状态(0=关闭 1=开放)',
    `password` varchar(255) NOT NULL DEFAULT '' COMMENT '房间密码(bcrypt,空为无密码)',
    `play_url` text COMMENT '解析后的播放地址(可选缓存)',
    `episode_index` int(11) NOT NULL DEFAULT 0 COMMENT '当前集数索引',
    `create_time` bigint NOT NULL DEFAULT 0 COMMENT '创建时间',
    `update_time` bigint NOT NULL DEFAULT 0 COMMENT '更新时间',
    PRIMARY KEY (`id`),
    KEY `idx_creator` (`creator_id`),
    KEY `idx_status` (`status`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8 COMMENT='一起看房间表';
CREATE TABLE `{prefix}idsapp_feedback` (
  `id` int(11) NOT NULL AUTO_INCREMENT,
  `content` text NOT NULL COMMENT '反馈内容',
  `email` varchar(255) DEFAULT '' COMMENT '邮箱',
  `create_time` int(11) DEFAULT 0 COMMENT '创建时间',
  `ip` varchar(50) DEFAULT '' COMMENT 'IP地址',
  `status` tinyint(1) DEFAULT 0 COMMENT '状态 0未处理 1已处理',
  PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='用户反馈表';
CREATE TABLE `{prefix}idsapp_custom_menu` (
  `id` int(11) NOT NULL AUTO_INCREMENT,
  `name` varchar(255) NOT NULL DEFAULT '' COMMENT '菜单名称',
  `icon` varchar(500) NOT NULL DEFAULT '' COMMENT '小图标URL',
  `url` varchar(500) NOT NULL DEFAULT '' COMMENT '跳转链接',
  `sort` int(11) DEFAULT 0 COMMENT '排序',
  `status` tinyint(1) DEFAULT 1 COMMENT '状态 0禁用 1启用',
  `create_time` int(11) DEFAULT 0 COMMENT '创建时间',
  PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='APP自定义菜单';
CREATE TABLE `{prefix}idsapp_player_parse` (
    `id` int(10) unsigned NOT NULL AUTO_INCREMENT,
    `name` varchar(100) NOT NULL DEFAULT '' COMMENT '规则名称',
    `url` varchar(500) NOT NULL DEFAULT '' COMMENT '解析接口地址',
    `sort` int(11) NOT NULL DEFAULT '0' COMMENT '排序',
    `status` tinyint(4) NOT NULL DEFAULT '0' COMMENT '0禁用 1启用',
    `create_time` int(10) unsigned NOT NULL DEFAULT '0',
    PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8 COMMENT='APP播放器解析规则';
CREATE TABLE `{prefix}idsapp_danmu` (
    `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
    `vod_id` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '影片/短剧ID',
    `url_position` int(10) unsigned NOT NULL DEFAULT '0' COMMENT '集数索引',
    `text` varchar(500) NOT NULL DEFAULT '' COMMENT '弹幕内容',
    `color` varchar(50) NOT NULL DEFAULT '' COMMENT '颜色',
    `time` bigint(20) unsigned NOT NULL DEFAULT '0' COMMENT '播放时间(秒)',
    `user_id` int(10) unsigned NOT NULL DEFAULT '0',
    `status` tinyint(4) NOT NULL DEFAULT '1' COMMENT '0隐藏 1显示',
    `create_time` int(10) unsigned NOT NULL DEFAULT '0',
    PRIMARY KEY (`id`),
    KEY `vod_id` (`vod_id`),
    KEY `status` (`status`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8 COMMENT='APP弹幕';

-- ----------------------------
-- APP default configuration
-- ----------------------------
INSERT INTO `{prefix}idsapp_config` (`id`, `name`, `desc`, `param_name`, `value`) VALUES (1, '开屏广告', '是否开启，0否1是', 'ad_splash_status', '1');
INSERT INTO `{prefix}idsapp_config` (`id`, `name`, `desc`, `param_name`, `value`) VALUES (2, '首页插屏广告', '是否开启，0否1是', 'ad_home_page_insert_status', '1');
INSERT INTO `{prefix}idsapp_config` (`id`, `name`, `desc`, `param_name`, `value`) VALUES (3, '后台返回app展示插屏的间隔', '时间，秒，最大99999999', 'ad_back_insert_interval_time', '30');
INSERT INTO `{prefix}idsapp_config` (`id`, `name`, `desc`, `param_name`, `value`) VALUES (4, '我的页面banner广告', '是否开启，0否1是', 'ad_mine_page_banner_status', '1');
INSERT INTO `{prefix}idsapp_config` (`id`, `name`, `desc`, `param_name`, `value`) VALUES (5, '详情页banner广告', '是否开启，0否1是', 'ad_detail_page_banner_status', '1');
INSERT INTO `{prefix}idsapp_config` (`id`, `name`, `desc`, `param_name`, `value`) VALUES (6, '搜索页面banner广告', '是否开启，0否1是', 'ad_search_page_banner_status', '1');
INSERT INTO `{prefix}idsapp_config` (`id`, `name`, `desc`, `param_name`, `value`) VALUES (7, '播放页激励视频观看间隔', '时间，秒，-1为关闭', 'ad_detail_page_reward_interval_time', '3600');
INSERT INTO `{prefix}idsapp_config` (`id`, `name`, `desc`, `param_name`, `value`) VALUES (8, '弹幕审核', '是否开启，0否1是', 'system_danmu_status', '0');
INSERT INTO `{prefix}idsapp_config` (`id`, `name`, `desc`, `param_name`, `value`) VALUES (9, '评论审核', '是否开启，0否1是', 'system_comment_status', '0');
INSERT INTO `{prefix}idsapp_config` (`id`, `name`, `desc`, `param_name`, `value`) VALUES (10, '注册用户审核', '是否开启，0否1是', 'system_register_user_status', '0');
INSERT INTO `{prefix}idsapp_config` (`id`, `name`, `desc`, `param_name`, `value`) VALUES (11, '用户自定义头像', '是否开启，0否1是', 'system_user_avatar_status', '1');
INSERT INTO `{prefix}idsapp_config` (`id`, `name`, `desc`, `param_name`, `value`) VALUES (12, '分享文案', '分享文案', 'app_share_text', '我正在使用免费追剧app，下载地址：');
INSERT INTO `{prefix}idsapp_config` (`id`, `name`, `desc`, `param_name`, `value`) VALUES (13, '联系方式文案', '联系方式文案', 'app_contact_text', 'QQ:666666');
INSERT INTO `{prefix}idsapp_config` (`id`, `name`, `desc`, `param_name`, `value`) VALUES (14, '联系方式链接', '联系方式链接', 'app_contact_url', 'https://www.google.com');
INSERT INTO `{prefix}idsapp_config` (`id`, `name`, `desc`, `param_name`, `value`) VALUES (15, '三方弹幕地址', '三方弹幕地址', 'third_danmu_url', '');
INSERT INTO `{prefix}idsapp_config` (`id`, `name`, `desc`, `param_name`, `value`) VALUES (16, '发现页地址', '留空首页不显示，填写后首页会多一个发现页tab', 'app_extra_find_url', '');
INSERT INTO `{prefix}idsapp_config` (`id`, `name`, `desc`, `param_name`, `value`) VALUES (17, '播放页插屏间隔次数', '每N次打开播放页需要播放广告，填N的值，0为关闭；弹激励视频时不会弹插屏', 'ad_detail_page_insert_times', '0');
INSERT INTO `{prefix}idsapp_config` (`id`, `name`, `desc`, `param_name`, `value`) VALUES (18, '下载激励视频间隔', '下载视频时，需要观看的激励视频观看间隔(秒)，-1为不展示', 'ad_detail_page_download_reward_interval_time', '-1');
INSERT INTO `{prefix}idsapp_config` (`id`, `name`, `desc`, `param_name`, `value`) VALUES (19, '催更激励视频间隔', '催更时，需要观看的激励视频观看间隔(秒)，-1为不展示', 'ad_detail_page_cuigeng_reward_interval_time', '-1');
INSERT INTO `{prefix}idsapp_config` (`id`, `name`, `desc`, `param_name`, `value`) VALUES (20, '签到观看激励视频积分', '签到观看激励视频成功后可领取积分，0为关闭', 'ad_watch_reward_points', '0');
INSERT INTO `{prefix}idsapp_config` (`id`, `name`, `desc`, `param_name`, `value`) VALUES (21, '每天签到观看激励视频次数', '每天签到可观看激励视频领取积分的次数，0为关闭', 'ad_watch_reward_times', '0');
INSERT INTO `{prefix}idsapp_config` (`id`, `name`, `desc`, `param_name`, `value`) VALUES (22, '视频模块', '是否开启，0否1是', 'system_vod_status', '1');
INSERT INTO `{prefix}idsapp_config` (`id`, `name`, `desc`, `param_name`, `value`) VALUES (23, '短剧模块', '是否开启，0否1是', 'system_drama_status', '0');
INSERT INTO `{prefix}idsapp_config` (`id`, `name`, `desc`, `param_name`, `value`) VALUES (24, '直播模块', '是否开启，0否1是', 'system_live_status', '0');
INSERT INTO `{prefix}idsapp_config` (`id`, `name`, `desc`, `param_name`, `value`) VALUES (25, '小说模块', '是否开启，0否1是', 'system_novel_status', '0');
INSERT INTO `{prefix}idsapp_config` (`id`, `name`, `desc`, `param_name`, `value`) VALUES (26, '漫画模块', '是否开启，0否1是', 'system_manga_status', '0');

-- ----------------------------
-- Initial data
-- ----------------------------
-- ----------------------------
-- Table data for mac_type
-- ----------------------------
INSERT INTO `{prefix}vod_type` VALUES ('1', '电影', 'dianying', '1', '1', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"动作,喜剧,爱情,科幻,犯罪,冒险,恐怖,动画,战争,悬疑,灾难,青春","area":"内地,中国香港,中国台湾,美国,日本,韩国,泰国,印度,英国,法国,德国,加拿大,西班牙,意大利,澳大利亚","lang":"","year":"2026,2025,2024,2023,2022,2021,2020,2019,2018,2017,2016,2015,2014,2013,2012,2011,2010,2009,2008,2007,2006,2005,2004,2003,2002,2001,2000","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}vod_type` VALUES ('2', '电视剧', 'dianshiju', '2', '1', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"爱情,都市,青春,奇幻,武侠,古装,科幻,猎奇,竞技,传奇,逆袭,军旅,家庭,喜剧,悬疑,谋权,革命,现实,刑侦,明国,IP改编","area":"内地,中国香港,中国台湾,美国,泰国,韩国,日本","lang":"","year":"2026,2025,2024,2023,2022,2021,2020,2019,2018,2017,2016,2015,2014,2013,2012,2011,2010,2009,2008,2007,2006,2005,2004,2003,2002,2001,2000","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}vod_type` VALUES ('3', '动漫', 'dongman', '3', '1', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"搞笑,经典,热血,催泪,治愈,猎奇,励志,战斗,后宫,机战,恋爱,百合,科幻,奇幻,推理,校园,运动,魔法,历史,伪娘,美少女,萝莉,亲子,青春,冒险,竞技,都市,日常,血腥,恐怖,游戏改,漫画改,轻小说改,偶像,音乐,悬疑,异世界,转生,穿越,职场,群像,AI动画,美食,超能力,喜剧,悲剧,爱情,动作,枪战,犯罪,惊悚,动画,家庭,魔幻,战争,剧情,末日,复仇,武侠,古风,灾难,原创,异能,小说改,AI漫剧,重生","area":"内地,日本,韩国,美国,英国,加拿大,墨西哥,欧美","lang":"","year":"2026,2025,2024,2023,2022,2021,2020,2019,2018,2017,2016,2015,2014,2013,2012,2011,2010,2009,2008,2007,2006,2005,2004,2003,2002,2001,2000","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}vod_type` VALUES ('4', '综艺', 'zongyi', '4', '1', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"游戏,脱口秀,音乐舞台,情感,生活,职场,喜剧,美食,潮流运动,电竞,推理,访谈,亲子,文化,互动,晚会,咨讯","area":"国内,海外","lang":"","year":"2026,2025,2024,2023,2022,2021,2020,2019,2018,2017,2016,2015,2014,2013,2012,2011,2010,2009,2008,2007,2006,2005,2004,2003,2002,2001,2000","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}manga_type` VALUES ('1', '国漫', 'guoman', '1', '12', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"节操,冒险,轻小说,爱情,魔幻,轻改,竞技,励志,奇幻,校园,搞笑,欢乐,萌系,热血,悬疑,性转,历史,战争,伪娘,格斗,科幻,后宫,生活,百合,四格,音乐,舞蹈,美食,职场,灵异,惊悚,治愈,耽美,重生,异界,机战,恐怖,末世,末日,战斗,玄幻,穿越,游戏,都市,系统,修仙,诡异,复仇,宫廷,女主,异能,逆袭,武侠,侦探,舰娘,AA,生存,转生,东方,长篇,仙侠,言情,性转换,病娇,魔法,歡樂向,推理,宅系,TL,C105,C108,古风,神鬼,网游","area":"","lang":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}manga_type` VALUES ('2', '韩漫', 'hanman', '2', '12', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"节操,冒险,轻小说,爱情,魔幻,轻改,竞技,励志,奇幻,校园,搞笑,欢乐,萌系,热血,悬疑,性转,历史,战争,伪娘,格斗,科幻,后宫,生活,百合,四格,音乐,舞蹈,美食,职场,灵异,惊悚,治愈,耽美,重生,异界,机战,恐怖,末世,末日,战斗,玄幻,穿越,游戏,都市,系统,修仙,诡异,复仇,宫廷,女主,异能,逆袭,武侠,侦探,舰娘,AA,生存,转生,东方,长篇,仙侠,言情,性转换,病娇,魔法,歡樂向,推理,宅系,TL,C105,C108,古风,神鬼,网游","area":"","lang":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}manga_type` VALUES ('3', '日漫', 'riman', '3', '12', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"节操,冒险,轻小说,爱情,魔幻,轻改,竞技,励志,奇幻,校园,搞笑,欢乐,萌系,热血,悬疑,性转,历史,战争,伪娘,格斗,科幻,后宫,生活,百合,四格,音乐,舞蹈,美食,职场,灵异,惊悚,治愈,耽美,重生,异界,机战,恐怖,末世,末日,战斗,玄幻,穿越,游戏,都市,系统,修仙,诡异,复仇,宫廷,女主,异能,逆袭,武侠,侦探,舰娘,AA,生存,转生,东方,长篇,仙侠,言情,性转换,病娇,魔法,歡樂向,推理,宅系,TL,C105,C108,古风,神鬼,网游","area":"","lang":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}art_type` VALUES ('1', '玄幻', 'cat1', '1', '2', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}art_type` VALUES ('2', '都市', 'cat2', '2', '2', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}art_type` VALUES ('3', '言情', 'cat3', '3', '2', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}art_type` VALUES ('4', '穿越', 'cat4', '4', '2', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}art_type` VALUES ('5', '青春', 'cat5', '5', '2', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}art_type` VALUES ('6', '仙侠', 'cat6', '6', '2', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}art_type` VALUES ('7', '灵异', 'cat7', '7', '2', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}art_type` VALUES ('8', '悬疑', 'cat8', '8', '2', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}art_type` VALUES ('9', '历史', 'cat9', '9', '2', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}art_type` VALUES ('10', '军事', 'cat10', '10', '2', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}art_type` VALUES ('11', '游戏', 'cat11', '11', '2', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}art_type` VALUES ('12', '竞技', 'cat12', '12', '2', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}art_type` VALUES ('13', '科幻', 'cat13', '13', '2', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}art_type` VALUES ('14', '职场', 'cat14', '14', '2', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}art_type` VALUES ('15', '官场', 'cat15', '15', '2', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}art_type` VALUES ('16', '现言', 'cat16', '16', '2', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}art_type` VALUES ('17', '审美', 'cat17', '17', '2', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}art_type` VALUES ('18', '网游', 'cat18', '18', '2', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}art_type` VALUES ('19', '武侠', 'cat19', '19', '2', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}art_type` VALUES ('20', '侦探', 'cat20', '20', '2', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}art_type` VALUES ('9', '竞技', 'cat9', '9', '2', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}art_type` VALUES ('10', '传奇', 'cat10', '10', '2', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}art_type` VALUES ('11', '逆袭', 'cat11', '11', '2', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}art_type` VALUES ('12', '军旅', 'cat12', '12', '2', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}art_type` VALUES ('13', '家庭', 'cat13', '13', '2', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}art_type` VALUES ('14', '喜剧', 'cat14', '14', '2', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}art_type` VALUES ('15', '悬疑', 'cat15', '15', '2', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}art_type` VALUES ('16', '谋权', 'cat16', '16', '2', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}art_type` VALUES ('17', '革命', 'cat17', '17', '2', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}art_type` VALUES ('18', '现实', 'cat18', '18', '2', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}art_type` VALUES ('19', '刑侦', 'cat19', '19', '2', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}art_type` VALUES ('20', '民国', 'cat20', '20', '2', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}art_type` VALUES ('21', 'IP改编', 'cat21', '21', '2', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}art_type` VALUES ('22', '动作', 'cat22', '22', '2', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}art_type` VALUES ('23', '犯罪', 'cat23', '23', '2', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}art_type` VALUES ('24', '冒险', 'cat24', '24', '2', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}art_type` VALUES ('25', '恐怖', 'cat25', '25', '2', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}art_type` VALUES ('26', '动画', 'cat26', '26', '2', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}art_type` VALUES ('27', '战争', 'cat27', '27', '2', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}art_type` VALUES ('28', '灾难', 'cat28', '28', '2', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}drama_type` VALUES ('1', '都市', 'dushi', '1', '13', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}drama_type` VALUES ('2', '复仇', 'fuchou', '2', '13', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}drama_type` VALUES ('3', '乡村', 'xiangcun', '3', '13', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}drama_type` VALUES ('4', '伦理', 'lunli', '4', '13', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}drama_type` VALUES ('5', '正能量', 'zhengnengliang', '5', '13', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}drama_type` VALUES ('6', '家庭', 'jiating', '6', '13', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}drama_type` VALUES ('7', '异能', 'yineng', '7', '13', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}drama_type` VALUES ('8', '古装', 'guzhuang', '8', '13', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}drama_type` VALUES ('9', '职场', 'zhichang', '9', '13', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}drama_type` VALUES ('10', '年代', 'niandai', '10', '13', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}drama_type` VALUES ('11', '修仙', 'xiuxian', '11', '13', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}drama_type` VALUES ('12', '言情', 'yanqing', '12', '13', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}drama_type` VALUES ('13', '爱情', 'aiqing', '13', '13', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}drama_type` VALUES ('14', '玄幻', 'xuanhuan', '14', '13', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}drama_type` VALUES ('15', '神豪', 'shenhao', '15', '13', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}drama_type` VALUES ('16', '悬疑', 'xuanyi', '16', '13', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}drama_type` VALUES ('17', '高武', 'gaowu', '17', '13', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}drama_type` VALUES ('18', '民国', 'minguo', '18', '13', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}drama_type` VALUES ('19', '奇幻', 'qihuan', '19', '13', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}drama_type` VALUES ('20', '喜剧', 'xiju', '20', '13', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}drama_type` VALUES ('21', '末世', 'moshi', '21', '13', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}drama_type` VALUES ('22', '传统文化', 'chuantongwenhua', '22', '13', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}drama_type` VALUES ('23', '娱乐圈', 'yulequan', '23', '13', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}drama_type` VALUES ('24', '虐恋', 'nuelian', '24', '13', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}drama_type` VALUES ('25', '灵异', 'lingyi', '25', '13', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}drama_type` VALUES ('26', '宅斗', 'zhadou', '26', '13', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}drama_type` VALUES ('27', '宫斗', 'gongdou', '27', '13', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}drama_type` VALUES ('28', '青春', 'qingchun', '28', '13', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}drama_type` VALUES ('29', '科幻', 'kehuan', '29', '13', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}drama_type` VALUES ('30', '诡异', 'guiyi', '30', '13', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}drama_type` VALUES ('31', '游戏', 'youxi', '31', '13', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}drama_type` VALUES ('32', '强者回归', 'qiangzhehuigui', '32', '13', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}drama_type` VALUES ('33', '后悔流', 'houhuiliu', '33', '13', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}drama_type` VALUES ('34', '古代', 'gudai', '34', '13', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}drama_type` VALUES ('35', '仙侠', 'xianxia', '35', '13', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}drama_type` VALUES ('36', '惊悚', 'jingsong', '36', '13', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}drama_type` VALUES ('37', '冒险', 'maoxian', '37', '13', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}drama_type` VALUES ('38', '解说', 'jieshuo', '38', '13', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
INSERT INTO `{prefix}drama_type` VALUES ('39', '战争', 'zhanzheng', '39', '13', '0', '1', 'type.html', 'show.html', 'detail.html', 'play.html', 'down.html', '', '', '', '', '{"class":"","area":"","lang":"","year":"","star":"","director":"","state":"","version":""}','','','');
