FROM php:8.4.24-fpm-alpine AS extension-build
RUN docker-php-ext-install pdo_mysql

FROM php:8.4.24-fpm-alpine
COPY LICENSE /usr/share/licenses/helenatrix/LICENSE
COPY --from=extension-build /usr/local/lib/php/extensions/ /usr/local/lib/php/extensions/
COPY --from=extension-build /usr/local/etc/php/conf.d/docker-php-ext-pdo_mysql.ini /usr/local/etc/php/conf.d/docker-php-ext-pdo_mysql.ini
RUN apk add --no-cache curl nginx openssl \
    && mkdir -p /run/nginx
COPY docker/web/nginx-helenatrix.conf /etc/nginx/nginx.conf
COPY docker/web/entrypoint-helenatrix.sh /usr/local/bin/entrypoint-helenatrix
COPY docker/web/php-helenatrix.ini /usr/local/etc/php/conf.d/helenatrix.ini
COPY database/migrate.php /opt/helenatrix-database/migrate.php
COPY database/migrations/ /opt/helenatrix-database/migrations/
COPY web/ /var/www/html/
RUN chown -R www-data:www-data /var/www/html
RUN sed -i 's/\r$//' /usr/local/bin/entrypoint-helenatrix \
    && chmod 755 /usr/local/bin/entrypoint-helenatrix
EXPOSE 8080 8443
HEALTHCHECK --interval=15s --timeout=5s --retries=10 CMD curl --fail --silent http://127.0.0.1:8080/login.php >/dev/null || exit 1
ENTRYPOINT ["entrypoint-helenatrix"]
CMD ["nginx", "-g", "daemon off;"]
