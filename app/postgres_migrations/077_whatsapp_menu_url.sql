ALTER TABLE whatsapp_options ADD COLUMN menu_url text NOT NULL DEFAULT ''
    CHECK (octet_length(menu_url) <= 1024);
