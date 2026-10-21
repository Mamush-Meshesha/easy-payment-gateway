import React from 'react';
import { useNavigate } from 'react-router-dom';
import { useDispatch, useSelector } from 'react-redux';
import { ShieldAlert, ArrowLeft, UserCheck, Shield } from 'lucide-react';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { setCredentials, logout } from '../store/slices/authSlice';
import type { RootState } from '../store/store';

const Unauthorized: React.FC = () => {
  const navigate = useNavigate();
  const dispatch = useDispatch();
  const { user } = useSelector((state: RootState) => state.auth);

  const switchToRole = (role: 'MERCHANT_OWNER' | 'SUPER_ADMIN') => {
    if (role === 'SUPER_ADMIN') {
      dispatch(
        setCredentials({
          user: {
            id: 'admin_demo_001',
            email: 'admin@easypay.et',
            role: 'SUPER_ADMIN',
            name: 'Platform Super Administrator',
          },
          accessToken: 'demo_super_admin_jwt_token',
        })
      );
      navigate('/admin');
    } else {
      dispatch(
        setCredentials({
          user: {
            id: 'merch_user_001',
            email: 'merchant@easypay.et',
            role: 'MERCHANT_OWNER',
            merchantId: 'merch_demo_12345',
            name: 'Demo Merchant Owner',
          },
          accessToken: 'demo_merchant_owner_jwt_token',
        })
      );
      navigate('/dashboard');
    }
  };

  return (
    <div className="min-h-screen bg-slate-950 text-slate-100 flex flex-col justify-center items-center p-6 relative overflow-hidden">
      {/* Background Glows */}
      <div className="absolute top-1/4 left-1/3 w-96 h-96 bg-red-500/10 rounded-full blur-[120px] pointer-events-none" />
      <div className="absolute bottom-1/4 right-1/3 w-96 h-96 bg-indigo-500/10 rounded-full blur-[120px] pointer-events-none" />

      <Card className="max-w-md w-full bg-slate-900/80 border-slate-800 shadow-2xl backdrop-blur-xl relative z-10">
        <CardContent className="pt-8 pb-8 px-6 text-center">
          <div className="w-16 h-16 mx-auto mb-5 rounded-2xl bg-red-500/10 border border-red-500/20 flex items-center justify-center text-red-400 shadow-inner">
            <ShieldAlert className="w-8 h-8" />
          </div>

          <h1 className="text-2xl font-bold tracking-tight text-white mb-2">Access Restricted</h1>
          <p className="text-sm text-slate-400 mb-6">
            You don't have the required role permissions to access this view.
            {user && (
              <span className="block mt-2 font-mono text-xs text-amber-400 bg-amber-950/40 border border-amber-800/50 rounded py-1 px-2 mx-auto w-fit">
                Current Role: {user.role}
              </span>
            )}
          </p>

          <div className="space-y-3 mb-6">
            <p className="text-xs font-semibold uppercase tracking-wider text-slate-500 mb-2">
              Quick Role Switch (Local Dev Demo)
            </p>
            <Button
              onClick={() => switchToRole('SUPER_ADMIN')}
              className="w-full bg-indigo-600 hover:bg-indigo-500 text-white flex items-center justify-center gap-2 py-2"
            >
              <Shield className="w-4 h-4" />
              Switch to Super Admin Portal
            </Button>

            <Button
              onClick={() => switchToRole('MERCHANT_OWNER')}
              className="w-full bg-emerald-600 hover:bg-emerald-500 text-white flex items-center justify-center gap-2 py-2"
            >
              <UserCheck className="w-4 h-4" />
              Switch to Merchant Dashboard
            </Button>
          </div>

          <div className="pt-4 border-t border-slate-800 flex justify-between items-center text-xs">
            <button
              onClick={() => navigate('/')}
              className="text-slate-400 hover:text-white flex items-center gap-1 transition-colors"
            >
              <ArrowLeft className="w-3.5 h-3.5" />
              Public Landing
            </button>
            <button
              onClick={() => {
                dispatch(logout());
                navigate('/login');
              }}
              className="text-red-400 hover:text-red-300 transition-colors"
            >
              Sign Out
            </button>
          </div>
        </CardContent>
      </Card>
    </div>
  );
};

export default Unauthorized;
