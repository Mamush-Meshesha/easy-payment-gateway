"use strict";
var __createBinding = (this && this.__createBinding) || (Object.create ? (function(o, m, k, k2) {
    if (k2 === undefined) k2 = k;
    var desc = Object.getOwnPropertyDescriptor(m, k);
    if (!desc || ("get" in desc ? !m.__esModule : desc.writable || desc.configurable)) {
      desc = { enumerable: true, get: function() { return m[k]; } };
    }
    Object.defineProperty(o, k2, desc);
}) : (function(o, m, k, k2) {
    if (k2 === undefined) k2 = k;
    o[k2] = m[k];
}));
var __setModuleDefault = (this && this.__setModuleDefault) || (Object.create ? (function(o, v) {
    Object.defineProperty(o, "default", { enumerable: true, value: v });
}) : function(o, v) {
    o["default"] = v;
});
var __importStar = (this && this.__importStar) || (function () {
    var ownKeys = function(o) {
        ownKeys = Object.getOwnPropertyNames || function (o) {
            var ar = [];
            for (var k in o) if (Object.prototype.hasOwnProperty.call(o, k)) ar[ar.length] = k;
            return ar;
        };
        return ownKeys(o);
    };
    return function (mod) {
        if (mod && mod.__esModule) return mod;
        var result = {};
        if (mod != null) for (var k = ownKeys(mod), i = 0; i < k.length; i++) if (k[i] !== "default") __createBinding(result, mod, k[i]);
        __setModuleDefault(result, mod);
        return result;
    };
})();
Object.defineProperty(exports, "__esModule", { value: true });
exports.getKafkaClient = void 0;
const kafkajs_1 = require("kafkajs");
const fs = __importStar(require("fs"));
let kafkaInstance = null;
const getKafkaClient = (clientId, brokers, tlsOptions) => {
    if (!kafkaInstance) {
        const config = {
            clientId,
            brokers,
            retry: {
                initialRetryTime: 100,
                retries: 8,
            },
        };
        const saslUsername = process.env.KAFKA_SASL_USERNAME;
        const saslPassword = process.env.KAFKA_SASL_PASSWORD;
        if (saslUsername && saslPassword) {
            config.ssl = { rejectUnauthorized: false };
            config.sasl = {
                mechanism: 'scram-sha-256', // Aiven and Confluent typically use scram-sha-256 or plain
                username: saslUsername,
                password: saslPassword,
            };
        }
        else if (tlsOptions) {
            config.ssl = {
                rejectUnauthorized: true,
                ca: [fs.readFileSync(tlsOptions.caPath, 'utf-8')],
                key: fs.readFileSync(tlsOptions.keyPath, 'utf-8'),
                cert: fs.readFileSync(tlsOptions.certPath, 'utf-8'),
            };
        }
        kafkaInstance = new kafkajs_1.Kafka(config);
    }
    return kafkaInstance;
};
exports.getKafkaClient = getKafkaClient;
