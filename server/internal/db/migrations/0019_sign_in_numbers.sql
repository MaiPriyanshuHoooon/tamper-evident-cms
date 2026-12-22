-- The number of a sign-in record goes into blocks, so the application account
-- cannot choose it: it may fill only the columns a sign-in gives (SDS §2.7).

REVOKE INSERT ON sign_ins FROM cms_app;
GRANT INSERT (user_id, at, ip) ON sign_ins TO cms_app;
