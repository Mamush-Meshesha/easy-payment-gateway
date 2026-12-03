import toast from 'react-hot-toast';
import React, { useState, useEffect } from 'react';
import { Link, useParams } from 'react-router-dom';
import { CreditCard, Smartphone, CheckCircle2, Lock, ChevronLeft, QrCode, ExternalLink } from 'lucide-react';
import { apiFetch } from '../../lib/api';
import { QrCodeDisplay } from '../../components/common/QrCodeDisplay';
import './Checkout.css';

const CheckoutPage: React.FC = () => {
  const { paymentId } = useParams();
  
  const [isLoading, setIsLoading] = useState(true);
  const [paymentData, setPaymentData] = useState<any>(null);
  const [selectedMethod, setSelectedMethod] = useState('card');
  const [phoneNumber, setPhoneNumber] = useState('');
  const [isProcessing, setIsProcessing] = useState(false);
  const [isSuccess, setIsSuccess] = useState(false);
  const [showQrPanel, setShowQrPanel] = useState(false);

  const [countdown, setCountdown] = useState<number | null>(null);

  useEffect(() => {
    const fetchPaymentInfo = async () => {
      try {
        const data = await apiFetch(`/api/v1/checkout/payments/${paymentId}`, {
          requireAuth: false,
        });
        
        setPaymentData({
          amount: data.amount,
          currency: data.currency || 'ETB',
          merchantName: data.merchantName || 'Merchant',
          status: data.status,
          allowedPaymentMethods: data.allowedPaymentMethods || ['CARD'],
          returnUrl: data.returnUrl,
          cancelUrl: data.cancelUrl,
        });

        if (data.status === 'SUCCEEDED') {
          setIsSuccess(true);
        }

        if (data.paymentMethod) {
          setSelectedMethod(data.paymentMethod.toLowerCase() === 'telebirr' ? 'telebirr' : 'card');
        } else if (data.allowedPaymentMethods && data.allowedPaymentMethods.length > 0) {
          setSelectedMethod(data.allowedPaymentMethods[0].toLowerCase());
        }
      } catch (err: any) {
        console.error('Failed to load payment checkout:', err);
        toast.error('Unable to load payment details. Please check the checkout link.');
        setPaymentData(null);
      } finally {
        setIsLoading(false);
      }
    };

    if (paymentId) fetchPaymentInfo();
  }, [paymentId]);

  useEffect(() => {
    if (isSuccess && paymentData?.returnUrl) {
      setCountdown(3);
      const timer = setInterval(() => {
        setCountdown((prev) => {
          if (prev === null || prev <= 1) {
            clearInterval(timer);
            handleReturnToMerchant();
            return 0;
          }
          return prev - 1;
        });
      }, 1000);
      return () => clearInterval(timer);
    }
  }, [isSuccess, paymentData?.returnUrl]);

  const handleReturnToMerchant = () => {
    if (paymentData?.returnUrl) {
      try {
        const redirectUrl = new URL(paymentData.returnUrl, window.location.origin);
        redirectUrl.searchParams.set('payment_id', paymentId || '');
        redirectUrl.searchParams.set('status', 'SUCCEEDED');
        window.location.href = redirectUrl.toString();
        return;
      } catch (e) {
        // Fallback for simple path
        const separator = paymentData.returnUrl.includes('?') ? '&' : '?';
        window.location.href = `${paymentData.returnUrl}${separator}payment_id=${paymentId}&status=SUCCEEDED`;
        return;
      }
    }
    window.history.back();
  };

  const handleCancelPayment = () => {
    if (paymentData?.cancelUrl) {
      try {
        const redirectUrl = new URL(paymentData.cancelUrl, window.location.origin);
        redirectUrl.searchParams.set('payment_id', paymentId || '');
        redirectUrl.searchParams.set('status', 'CANCELLED');
        window.location.href = redirectUrl.toString();
        return;
      } catch (e) {
        const separator = paymentData.cancelUrl.includes('?') ? '&' : '?';
        window.location.href = `${paymentData.cancelUrl}${separator}payment_id=${paymentId}&status=CANCELLED`;
        return;
      }
    }
    window.history.back();
  };

  const handlePayment = async (e: React.FormEvent) => {
    e.preventDefault();
    setIsProcessing(true);
    
    try {
      const result = await apiFetch(`/api/v1/checkout/payments/${paymentId}/process`, {
        method: 'POST',
        requireAuth: false,
        body: JSON.stringify({
          paymentMethod: selectedMethod,
          phoneNumber: selectedMethod === 'telebirr' ? `+251${phoneNumber.replace(/^\+?251|^0/, '')}` : undefined,
        }),
      });
      if (result.status === 'SUCCEEDED') {
        setIsSuccess(true);
      } else if (result.status === 'REQUIRES_ACTION' && result.checkout_url) {
        toast.loading('Redirecting to Telebirr H5 checkout...');
        window.location.href = result.checkout_url;
      } else if (result.status === 'PENDING') {
        toast.success(result.message || 'Payment prompt sent to phone. Please confirm on your device.');
      } else {
        toast.error('Payment status: ' + (result.message || result.status));
      }
    } catch (err: any) {
      console.error(err);
      toast.error(err.message || 'An error occurred while processing your payment. Please try again.');
    } finally {
      setIsProcessing(false);
    }
  };

  if (isLoading) {
    return (
      <div className="checkout-loading-screen">
        <div className="checkout-spinner-ring"></div>
      </div>
    );
  }

  if (!paymentData) {
    return (
      <div className="checkout-page-container">
        <div className="checkout-success-container">
          <h2 className="success-heading" style={{ color: '#ef4444' }}>Payment Session Error</h2>
          <p className="success-subheading">Unable to load the requested payment session or it has expired.</p>
          <button className="checkout-btn-secondary" onClick={() => window.history.back()}>
            Go Back
          </button>
        </div>
      </div>
    );
  }

  if (isSuccess) {
    return (
      <div className="checkout-page-container">
        <div className="checkout-success-container">
          <div className="success-checkmark-circle">
            <CheckCircle2 size={48} className="text-green-500" />
          </div>
          <h2 className="success-heading">Payment successful</h2>
          <p className="success-subheading">Thank you for your payment to {paymentData.merchantName}.</p>
          
          <div className="success-details-box">
            <div className="detail-row">
              <span className="detail-label">Amount paid</span>
              <span className="detail-value">{(paymentData.amount / 100).toFixed(2)} {paymentData.currency}</span>
            </div>
            <div className="detail-row">
              <span className="detail-label">Reference</span>
              <span className="detail-value font-mono">{paymentId?.split('-')[0]}</span>
            </div>
          </div>

          {countdown !== null && countdown > 0 && (
            <p className="text-sm text-gray-500 mb-3" style={{ fontSize: '0.875rem', color: '#6b7280', margin: '0.75rem 0' }}>
              Redirecting back to {paymentData.merchantName} in {countdown}s...
            </p>
          )}
          
          <button className="checkout-btn-secondary" onClick={handleReturnToMerchant}>
            Return to merchant
          </button>
        </div>
      </div>
    );
  }

  return (
    <div className="checkout-page-container">
      <div className="checkout-two-column-layout">
        
        {/* Left Column: Summary */}
        <div className="checkout-summary-column">
          <div className="summary-header">
            <button className="back-link" onClick={handleCancelPayment}>
              <ChevronLeft size={16} /> Back
            </button>
            <div className="merchant-brand">{paymentData.merchantName}</div>
          </div>
          
          <div className="summary-amount-section">
            <div className="summary-amount-label">Pay {paymentData.merchantName}</div>
            <div className="summary-amount-value">
              <span className="summary-currency">{paymentData.currency}</span>
              {(paymentData.amount / 100).toFixed(2)}
            </div>
          </div>

          <div className="summary-items">
            <div className="summary-item-row">
              <span>Total due</span>
              <span className="font-semibold">{paymentData.currency} {(paymentData.amount / 100).toFixed(2)}</span>
            </div>
          </div>

          {paymentId && (
            <div style={{ marginTop: '1.25rem' }}>
              <button
                type="button"
                onClick={() => setShowQrPanel((prev) => !prev)}
                style={{
                  width: '100%',
                  display: 'flex',
                  alignItems: 'center',
                  justifyContent: 'center',
                  gap: '0.5rem',
                  padding: '0.75rem 1rem',
                  borderRadius: '12px',
                  border: '1px solid rgba(255, 255, 255, 0.14)',
                  background: showQrPanel ? 'rgba(99, 102, 241, 0.22)' : 'rgba(255, 255, 255, 0.06)',
                  color: '#e2e8f0',
                  fontSize: '0.875rem',
                  fontWeight: 600,
                  cursor: 'pointer',
                }}
              >
                <QrCode size={16} />
                {showQrPanel ? 'Hide Checkout QR Code' : 'Scan QR Code with Phone'}
              </button>

              {showQrPanel && (
                <div style={{ marginTop: '0.85rem', display: 'flex', flexDirection: 'column', gap: '0.6rem', alignItems: 'center' }}>
                  <QrCodeDisplay
                    value={`${window.location.origin}/checkout/${paymentId}`}
                    size={164}
                    title="Scan to Open on Phone"
                    downloadFileName={`easypay-checkout-${paymentId.slice(0, 8)}.png`}
                    compact
                  />
                  <Link
                    to={`/qr/${paymentId}`}
                    target="_blank"
                    rel="noopener noreferrer"
                    style={{
                      display: 'inline-flex',
                      alignItems: 'center',
                      gap: '0.35rem',
                      color: '#a5b4fc',
                      fontSize: '0.8rem',
                      fontWeight: 600,
                      textDecoration: 'none',
                    }}
                  >
                    Open fullscreen QR display
                    <ExternalLink size={13} />
                  </Link>
                </div>
              )}
            </div>
          )}
        </div>

        {/* Right Column: Payment Form */}
        <div className="checkout-form-column">
          <div className="checkout-form-container">
            <h3 className="form-section-title">Payment method</h3>
            
            <div className="payment-method-tabs">
              {paymentData?.allowedPaymentMethods?.includes('CARD') && (
                <button 
                  type="button"
                  className={`method-tab ${selectedMethod === 'card' ? 'active' : ''}`}
                  onClick={() => setSelectedMethod('card')}
                >
                  <CreditCard size={18} />
                  Card
                </button>
              )}
              {paymentData?.allowedPaymentMethods?.includes('TELEBIRR') && (
                <button 
                  type="button"
                  className={`method-tab ${selectedMethod === 'telebirr' ? 'active' : ''}`}
                  onClick={() => setSelectedMethod('telebirr')}
                >
                  <Smartphone size={18} />
                  Telebirr
                </button>
              )}
            </div>

            <form onSubmit={handlePayment} className="payment-form">
              {selectedMethod === 'card' ? (
                <>
                  <div className="input-group">
                    <label>Card information</label>
                    <div className="card-input-wrapper">
                      <CreditCard size={18} className="input-icon" />
                      <input type="text" placeholder="1234 5678 9101 1121" className="checkout-input card-number-input" required />
                      <input type="text" placeholder="MM / YY" className="checkout-input card-expiry-input" required />
                      <input type="text" placeholder="CVC" className="checkout-input card-cvc-input" required />
                    </div>
                  </div>
                  <div className="input-group">
                    <label>Name on card</label>
                    <input type="text" className="checkout-input" required />
                  </div>
                </>
              ) : (
                <div className="input-group">
                  <label>Mobile Number</label>
                  <div className="phone-input-wrapper">
                    <span className="phone-prefix">+251</span>
                    <input 
                      type="tel" 
                      placeholder="911 234 567" 
                      className="checkout-input phone-input" 
                      value={phoneNumber}
                      onChange={(e) => setPhoneNumber(e.target.value)}
                      required 
                    />
                  </div>
                  <p className="input-hint">You will receive a prompt on your phone to confirm the payment.</p>
                </div>
              )}

              <button 
                type="submit" 
                className={`checkout-submit-btn ${isProcessing ? 'processing' : ''}`}
                disabled={isProcessing}
              >
                {isProcessing ? (
                  <span className="spinner-small"></span>
                ) : (
                  `Pay ${(paymentData.amount / 100).toFixed(2)} ${paymentData.currency}`
                )}
              </button>
            </form>

            <div className="secure-checkout-footer">
              <Lock size={12} />
              <span>Payments are secure and encrypted.</span>
            </div>
          </div>
        </div>

      </div>
    </div>
  );
};

export default CheckoutPage;
