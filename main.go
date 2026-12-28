package main

import (
	"context"

	"net/http"
	"time"

	"runtime"

	"github.com/antonybholmes/go-edb-auth-service/config"
	accountroutes "github.com/antonybholmes/go-edb-auth-service/routes/account"
	"github.com/antonybholmes/go-sys/env"
	awsauth "github.com/antonybholmes/go-web/auth/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/antonybholmes/go-users/client"
	"github.com/antonybholmes/go-users/middleware"
	"github.com/antonybholmes/go-users/session"

	"github.com/antonybholmes/go-web"
	webmiddleware "github.com/antonybholmes/go-web/middleware"
	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"

	userdb "github.com/antonybholmes/go-users/db"
	usersmiddleware "github.com/antonybholmes/go-users/middleware"

	awsweb "github.com/antonybholmes/go-web/aws"

	_ "github.com/mattn/go-sqlite3"

	historycache "github.com/antonybholmes/go-users/cache/history"
	usercache "github.com/antonybholmes/go-users/cache/user"

	//ginjson "github.com/gin-gonic/gin/codec/json"

	// Importing this package sets GOMEMLIMIT automatically from the cgroup memory limit.
	// By default, it sets GOMEMLIMIT to 90% of the cgroup memory limit.
	// Set the AUTOMEMLIMIT environment variable to a ratio in (0.0, 1.0], or "off".
	_ "github.com/KimMachineGun/automemlimit"
)

type (
	AboutHandler struct {
		Config *config.AppConfig
	}
)

var (
	rdb *redis.Client
)

func initCaches(cfg *config.AppConfig) {
	usercache.Init(time.Duration(cfg.Cache.Users.TTLmins)*time.Minute,
		cfg.Cache.Users.MaxSize)

	historycache.Init(time.Duration(cfg.Cache.History.TTLmins)*time.Minute,
		cfg.Cache.History.MaxSize)
}

func initDatabases(pool *pgxpool.Pool, cfg *config.AppConfig) {
	userdb.Init(pool)

}

func (h *AboutHandler) aboutHandler(c *gin.Context) {
	web.MakeDataResp(c, "", h.Config.App.Version)
}

func (h *AboutHandler) infoHandler(c *gin.Context) {

	validator, err := session.NewValidator(c).CheckClientInfo().Ok()

	if err != nil {
		web.BadReqResp(c, err)
		return
	}

	web.MakeDataResp(c, "", client.InfoResp{
		Arch:       runtime.GOARCH,
		ClientInfo: validator.ClientInfo,
	})
}

func setupMiddleware(r *gin.Engine, cfg *config.AppConfig) {

	corsConfig := cors.Config{
		AllowOrigins:     cfg.Cors.AllowOrigins,
		AllowMethods:     cfg.Cors.AllowMethods,
		AllowHeaders:     cfg.Cors.AllowHeaders,
		AllowCredentials: cfg.Cors.AllowCredentials,
		MaxAge:           time.Duration(cfg.Cors.MaxAge) * time.Second,
	}

	env.Debug().Msgf("CORS configuration: %+v", corsConfig)

	r.Use(gin.Recovery()) // Recover from panics

	r.Use(cors.New(corsConfig))                   // Check CORS first
	r.Use(webmiddleware.ErrorHandlerMiddleware()) // Handle errors early
	r.Use(webmiddleware.LoggingMiddleware())      // Log relevant requests only

}

func registerAppRoutesV1(
	ctx context.Context,
	r *gin.Engine,
	pool *pgxpool.Pool,

	jwtUserMiddleWare gin.HandlerFunc,

	claimsParser *middleware.UserJWTParser,

	appconfig *config.AppConfig) {

	aboutHandler := &AboutHandler{
		Config: appconfig,
	}

	v1 := r.Group("/v1") //, webmiddleware.ValidateQueryMiddleware())

	v1.GET("/about", aboutHandler.aboutHandler)
	v1.GET("/info", aboutHandler.infoHandler)

	accountroutes.RegisterRoutes(v1, jwtUserMiddleWare, appconfig)

}

func main() {
	env.Load()

	if env.IsProduction() {
		env.Debug().Msg("running in production mode")
		gin.SetMode(gin.ReleaseMode)
	} else {
		env.Debug().Msg("running in development mode")
		gin.SetMode(gin.DebugMode)
	}

	ctx := context.Background()

	awsCfg, err := awsconfig.LoadDefaultConfig(ctx)
	if err != nil {
		env.Fatal().Msgf("load AWS configuration: %v", err)
	}

	ssmClient := ssm.NewFromConfig(awsCfg)

	ssmEdbStore := awsweb.NewSSMStore(ssmClient, "/edb-server")

	appconfig := config.Load(ctx, ssmClient)

	env.SetAppName(config.AppName)

	pool, err := pgxpool.New(ctx, appconfig.Databases.User.DatabaseURL)
	if err != nil {
		env.Fatal().Msgf("configure PostgreSQL pool: %v", err)
	}

	initCaches(appconfig)

	initDatabases(pool, appconfig)

	ssmKeyStore := awsauth.NewSSMKeyStore(ssmEdbStore)

	key := ssmKeyStore.CurrrentKey(ctx)

	claimsParser := usersmiddleware.NewUserJWTParser(webmiddleware.NewJwtClaimsECDSAParser(key.PublicKey))
	jwtUserMiddleWare := usersmiddleware.UserJWTMiddleware(claimsParser)

	router := gin.New()
	router.RedirectTrailingSlash = false // Prevents 301 redirects that break CORS

	// We should set nginx as a trusted proxy in app.trustedProxies so
	// that we can record ip addresses correctly.
	router.SetTrustedProxies(appconfig.Server.TrustedProxies)

	setupMiddleware(router, appconfig)

	registerAppRoutesV1(ctx,
		router,
		pool,

		jwtUserMiddleWare,

		claimsParser,

		appconfig)

	// Load cryptographic keys from the ./keys directory and register the JWKS route
	// bundle, err := auth.LoadKeysFromDir(ctx, "./keys")
	// if err != nil {
	// 	log.Fatal().Msgf("load keys from dir: %v", err)
	// }

	//bundle := ssmKeyStore.LoadKeyBundle(ctx)

	// if err := jwks.RegisterJWKSRoute(router, bundle.Store); err != nil {
	// 	log.Fatal().Msgf("register JWKS route: %v", err)
	// }

	env.Info().Msgf("starting server on %s", appconfig.Server.Port)

	// for _, route := range router.Routes() {
	// 	fmt.Printf("%s %s\n", route.Method, route.Path)
	// }

	//router.Run(appconfig.Server.Port)

	srv := &http.Server{
		Addr:           appconfig.Server.Port,
		Handler:        router, // your *gin.Engine
		ReadTimeout:    time.Duration(appconfig.Server.ReadTimeoutSeconds) * time.Second,
		WriteTimeout:   time.Duration(appconfig.Server.WriteTimeoutSeconds) * time.Second,
		IdleTimeout:    time.Duration(appconfig.Server.IdleTimeoutSeconds) * time.Second,
		MaxHeaderBytes: appconfig.Server.MaxHeaderBytes,
	}

	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		env.Fatal().Msgf("server failed: %v", err)
	}
}
